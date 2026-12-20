package files

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strconv"
	"strings"
	"sync"

	"telesrv/internal/domain"

	"go.uber.org/zap"
	xdraw "golang.org/x/image/draw"
)

// 图片消息的 'm' 必须是真正缩小后的缩略图，而不是原图字节；否则聊天列表预览会
// 拉取完整原图。'x' 仍是原始大图（尺寸不超过原图时保留原始字节，不重新编码）。
const (
	photoThumbType           = "m"
	photoMessageThumbMaxSide = 320
	photoThumbJPEGQuality    = 80
)

// renderPhotoThumbnail 把 src 按 dstW×dstH 缩放（保持宽高比，不裁剪；spec 由
// scaleDown 按原图宽高比生成）。源是 PNG 时输出 PNG（保留透明通道），其余源输出
// JPEG。目标尺寸不小于原图时不重新编码，changed=false 让调用方原样保留原始字节。
func renderPhotoThumbnail(original []byte, src image.Image, format string, dstW, dstH int) (rendition []byte, changed bool, err error) {
	if dstW <= 0 || dstH <= 0 {
		return nil, false, nil
	}
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 || (dstW >= srcW && dstH >= srcH) {
		return nil, false, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)
	var buf bytes.Buffer
	if isPNGSource(original, format) {
		if err := png.Encode(&buf, dst); err != nil {
			return nil, false, err
		}
	} else if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: photoThumbJPEGQuality}); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}

func isPNGSource(original []byte, format string) bool {
	return format == "png" || imageMimeType(original) == "image/png"
}

// photoThumbFreshCache 记住已确认无需回填的 'm' location_key→object_key，避免每次
// getFile 分块请求都为同一缩略图额外查询一次 photos 与兄弟尺寸的 blob 行。写入路径
// （新上传）与回填成功后都会标记；object_key 变化（例如被回填替换）时自然失效。
type photoThumbFreshCache struct {
	mu   sync.Mutex
	keys map[string]string
}

const photoThumbFreshCacheMax = 1 << 16

func newPhotoThumbFreshCache() *photoThumbFreshCache {
	return &photoThumbFreshCache{keys: make(map[string]string, 1024)}
}

func (c *photoThumbFreshCache) isFresh(locationKey, objectKey string) bool {
	if c == nil || locationKey == "" || objectKey == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keys[locationKey] == objectKey
}

func (c *photoThumbFreshCache) mark(locationKey, objectKey string) {
	if c == nil || locationKey == "" || objectKey == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.keys) >= photoThumbFreshCacheMax {
		c.keys = make(map[string]string, 1024)
	}
	c.keys[locationKey] = objectKey
}

func (s *Service) markPhotoThumbFresh(locationKey, objectKey string) {
	if s == nil || s.photoThumbFresh == nil {
		return
	}
	s.photoThumbFresh.mark(locationKey, objectKey)
}

func parsePhotoLocationKey(locationKey string) (photoID int64, sizeType string, ok bool) {
	if !strings.HasPrefix(locationKey, "photo:") {
		return 0, "", false
	}
	rest := strings.TrimPrefix(locationKey, "photo:")
	i := strings.IndexByte(rest, ':')
	if i <= 0 || i >= len(rest)-1 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(rest[:i], 10, 64)
	if err != nil || id <= 0 {
		return 0, "", false
	}
	sizeType = rest[i+1:]
	if sizeType == "" || strings.ContainsRune(sizeType, ':') {
		return 0, "", false
	}
	return id, sizeType, true
}

// photoMessageThumbSpec 只接受图片消息照片：同时有 default 的 'm' 与 'x' 尺寸，
// 且 'm' 的宣告尺寸是缩略图级别（max(W,H) ≤ 320）。头像（s/a/c）、种子头像和
// 文档缩略图都不会命中。
func photoMessageThumbSpec(photo domain.Photo) (domain.PhotoSize, bool) {
	var m, x *domain.PhotoSize
	for i := range photo.Sizes {
		size := &photo.Sizes[i]
		if size.Kind != domain.PhotoSizeKindDefault {
			continue
		}
		switch size.Type {
		case photoThumbType:
			m = size
		case "x":
			x = size
		}
	}
	if m == nil || x == nil || m.W <= 0 || m.H <= 0 {
		return domain.PhotoSize{}, false
	}
	if maxInt(m.W, m.H) > photoMessageThumbMaxSide {
		return domain.PhotoSize{}, false
	}
	return *m, true
}

// photoThumbBlobStale 判断该 'm' blob 是否还是旧版共享原图：旧实现把 'm' 与同照片
// 其余尺寸（如 'x'）全部指向同一个 object_key。只要存在一个兄弟尺寸行共享同一
// object_key 即为陈旧。新上传或已回填的 'm' 拥有独立 object_key（或原图本身已
// ≤ 缩略图尺寸，此时无需改写）。
func (s *Service) photoThumbBlobStale(ctx context.Context, photo domain.Photo, blob domain.FileBlob) (bool, error) {
	if blob.ObjectKey == "" {
		return false, nil
	}
	for _, size := range photo.Sizes {
		if size.Kind != domain.PhotoSizeKindDefault || size.Type == "" || size.Type == photoThumbType {
			continue
		}
		sibling, found, err := s.media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:%s", photo.ID, size.Type))
		if err != nil {
			return false, err
		}
		if found && sibling.ObjectKey != "" && sibling.ObjectKey == blob.ObjectKey {
			return true, nil
		}
	}
	return false, nil
}

// maybeBackfillPhotoThumb 为历史图片消息的 'm' 缩略图做惰性回填：首次被 getFile
// 请求且仍共享原图 blob 时，生成真正的缩略图、以同一 location_key 持久化新对象，
// 返回更新后的 blob；后续分块请求直接命中新对象。任何失败都回退到原 blob，不让
// 下载失败。并发请求通过 singleflight 合并；多进程并发时缩略图渲染是确定性的，
// PutFileBlob 是 upsert，结果幂等。
func (s *Service) maybeBackfillPhotoThumb(ctx context.Context, locationKey string, blob domain.FileBlob) domain.FileBlob {
	if s == nil || blob.ObjectKey == "" {
		return blob
	}
	if s.photoThumbFresh != nil && s.photoThumbFresh.isFresh(locationKey, blob.ObjectKey) {
		return blob
	}
	photoID, sizeType, ok := parsePhotoLocationKey(locationKey)
	if !ok || sizeType != photoThumbType {
		return blob
	}
	v, err, _ := s.photoThumbSF.Do(locationKey, func() (any, error) {
		return s.backfillPhotoThumb(ctx, locationKey, photoID, blob), nil
	})
	if err != nil {
		return blob
	}
	updated, ok := v.(domain.FileBlob)
	if !ok || updated.ObjectKey == "" {
		return blob
	}
	return updated
}

func (s *Service) backfillPhotoThumb(ctx context.Context, locationKey string, photoID int64, blob domain.FileBlob) domain.FileBlob {
	photo, found, err := s.media.GetPhoto(ctx, photoID)
	if err != nil || !found {
		return blob
	}
	spec, ok := photoMessageThumbSpec(photo)
	if !ok {
		return blob
	}
	stale, err := s.photoThumbBlobStale(ctx, photo, blob)
	if err != nil {
		return blob
	}
	if !stale {
		s.markPhotoThumbFresh(locationKey, blob.ObjectKey)
		return blob
	}
	if blob.Size <= 0 {
		return blob
	}
	backend, err := s.backendFor(blob.Backend)
	if err != nil {
		return blob
	}
	data, total, err := backend.GetRange(ctx, blob.ObjectKey, 0, blob.Size)
	if err != nil || total != blob.Size || int64(len(data)) != blob.Size {
		return blob
	}
	src, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return blob
	}
	rendition, changed, err := renderPhotoThumbnail(data, src, format, spec.W, spec.H)
	if err != nil || !changed {
		// 原图本身已经 ≤ 宣告尺寸：保留原字节，记为已检查。
		s.markPhotoThumbFresh(locationKey, blob.ObjectKey)
		return blob
	}
	objectKey, err := s.blobs.Put(ctx, rendition)
	if err != nil {
		return blob
	}
	newBlob := domain.FileBlob{
		LocationKey: locationKey,
		Backend:     domain.MediaBackend(s.blobs.Name()),
		ObjectKey:   objectKey,
		Size:        int64(len(rendition)),
		MimeType:    imageMimeType(rendition),
	}
	if err := s.media.PutFileBlob(ctx, newBlob); err != nil {
		return blob
	}
	s.blobCache.put(locationKey, newBlob)
	s.prewarmSmallBlob(objectKey, rendition)
	s.markPhotoThumbFresh(locationKey, objectKey)
	s.updatePhotoThumbSize(ctx, photo, spec.Type, len(rendition))
	return newBlob
}

// updatePhotoThumbSize 把 photos.sizes 里该 'm' 尺寸的 size 更新为缩略图实际字节数，
// 使之后重新拉取 photo 对象的客户端拿到与实际 blob 一致的大小。旧客户端即使缓存了
// 旧的大 size，在新 blob 较短时会在读到短块/空块后结束下载。更新失败不影响下载。
func (s *Service) updatePhotoThumbSize(ctx context.Context, photo domain.Photo, sizeType string, size int) {
	sizes := append([]domain.PhotoSize(nil), photo.Sizes...)
	changed := false
	for i := range sizes {
		if sizes[i].Kind == domain.PhotoSizeKindDefault && sizes[i].Type == sizeType && sizes[i].Size != size {
			sizes[i].Size = size
			changed = true
		}
	}
	if !changed {
		return
	}
	photo.Sizes = sizes
	if err := s.media.PutPhoto(ctx, photo); err != nil {
		s.log.Warn("update photo thumbnail size failed",
			zap.Int64("photo_id", photo.ID),
			zap.Int("size", size),
			zap.Error(err))
	}
}
