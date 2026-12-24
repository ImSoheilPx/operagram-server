package files

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"sync"
	"testing"

	"telesrv/internal/domain"
)

func TestCreatePhotoFromBytesRendersRealMessageThumbnail(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	svc := NewService(media, blobs, 2, WithVideoThumbnailer(nil))
	data := testJPEG(t, 1000, 750)

	photo, err := svc.CreatePhotoFromBytes(ctx, data)
	if err != nil {
		t.Fatalf("CreatePhotoFromBytes: %v", err)
	}
	if len(photo.Sizes) != 3 {
		t.Fatalf("photo sizes = %+v, want m, x, and y", photo.Sizes)
	}
	byType := map[string]domain.PhotoSize{}
	for _, size := range photo.Sizes {
		byType[size.Type] = size
	}
	if size := byType["x"]; size.W != 800 || size.H != 600 {
		t.Fatalf("x preview = %+v, want 800x600", size)
	}
	mSize, okM := byType["m"]
	xSize, okX := byType["y"]
	if !okM || !okX || mSize.W != 320 || mSize.H != 240 || xSize.W != 1000 || xSize.H != 750 {
		t.Fatalf("advertised sizes = %+v, want m 320x240 and x 1000x750", photo.Sizes)
	}

	mBlob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:m", photo.ID))
	if err != nil || !found {
		t.Fatalf("m blob found=%v err=%v", found, err)
	}
	if mBlob.MimeType != "image/jpeg" || mBlob.Size != int64(mSize.Size) {
		t.Fatalf("m blob mime=%q size=%d, want image/jpeg size=%d", mBlob.MimeType, mBlob.Size, mSize.Size)
	}
	mBytes, err := blobs.Get(ctx, mBlob.ObjectKey)
	if err != nil {
		t.Fatalf("read m blob: %v", err)
	}
	mImg, format, err := image.Decode(bytes.NewReader(mBytes))
	if err != nil {
		t.Fatalf("decode m blob: %v", err)
	}
	if format != "jpeg" || mImg.Bounds().Dx() != 320 || mImg.Bounds().Dy() != 240 {
		t.Fatalf("m rendition = %s %dx%d, want jpeg 320x240", format, mImg.Bounds().Dx(), mImg.Bounds().Dy())
	}
	if len(mBytes)*3 > len(data) {
		t.Fatalf("m rendition size=%d not much smaller than original=%d", len(mBytes), len(data))
	}

	xBlob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:y", photo.ID))
	if err != nil || !found {
		t.Fatalf("x blob found=%v err=%v", found, err)
	}
	if xBlob.ObjectKey == mBlob.ObjectKey {
		t.Fatal("m and x share one object key, want distinct renditions")
	}
	xBytes, err := blobs.Get(ctx, xBlob.ObjectKey)
	if err != nil {
		t.Fatalf("read x blob: %v", err)
	}
	if !bytes.Equal(xBytes, data) || xBlob.Size != int64(len(data)) || xSize.Size != len(data) {
		t.Fatalf("x blob = %d bytes, want original %d bytes", len(xBytes), len(data))
	}

	chunk, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{
		LocationKey: fmt.Sprintf("photo:%d:m", photo.ID),
		Limit:       1 << 20,
	})
	if err != nil || !found {
		t.Fatalf("GetFile m found=%v err=%v", found, err)
	}
	if !bytes.Equal(chunk.Bytes, mBytes) || chunk.Total != int64(len(mBytes)) || chunk.MimeType != "image/jpeg" {
		t.Fatalf("GetFile m total=%d bytes=%d mime=%q, want rendition %d", chunk.Total, len(chunk.Bytes), chunk.MimeType, len(mBytes))
	}
}

func TestCreatePhotoFromBytesKeepsSmallOriginalWithoutReencode(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	svc := NewService(media, blobs, 2, WithVideoThumbnailer(nil))
	data := testJPEG(t, 200, 150)

	photo, err := svc.CreatePhotoFromBytes(ctx, data)
	if err != nil {
		t.Fatalf("CreatePhotoFromBytes: %v", err)
	}
	if len(photo.Sizes) != 2 {
		t.Fatalf("photo sizes = %+v, want m and x", photo.Sizes)
	}
	for _, size := range photo.Sizes {
		if size.W != 200 || size.H != 150 {
			t.Fatalf("size %s advertised %dx%d, want 200x150", size.Type, size.W, size.H)
		}
		blob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:%s", photo.ID, size.Type))
		if err != nil || !found {
			t.Fatalf("blob %s found=%v err=%v", size.Type, found, err)
		}
		got, err := blobs.Get(ctx, blob.ObjectKey)
		if err != nil {
			t.Fatalf("read %s blob: %v", size.Type, err)
		}
		if !bytes.Equal(got, data) || blob.Size != int64(len(data)) || size.Size != len(data) {
			t.Fatalf("size %s blob was re-encoded (len=%d want %d)", size.Type, len(got), len(data))
		}
	}
}

func TestCreatePhotoFromBytesRendersTransparentPNGThumbnail(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	svc := NewService(media, blobs, 2, WithVideoThumbnailer(nil))
	img := image.NewNRGBA(image.Rect(0, 0, 1000, 333))
	for y := 60; y < 270; y++ {
		for x := 200; x < 800; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 220, G: 40, B: 60, A: 180})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	data := buf.Bytes()

	photo, err := svc.CreatePhotoFromBytes(ctx, data)
	if err != nil {
		t.Fatalf("CreatePhotoFromBytes: %v", err)
	}
	byType := map[string]domain.PhotoSize{}
	for _, size := range photo.Sizes {
		byType[size.Type] = size
	}
	mAdvertised := byType["m"]
	if mAdvertised.W != 320 || mAdvertised.H != 106 {
		t.Fatalf("m advertised = %dx%d, want 320x106", mAdvertised.W, mAdvertised.H)
	}
	mBlob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:m", photo.ID))
	if err != nil || !found {
		t.Fatalf("m blob found=%v err=%v", found, err)
	}
	if mBlob.MimeType != "image/png" {
		t.Fatalf("m blob mime=%q, want image/png for PNG source", mBlob.MimeType)
	}
	mBytes, err := blobs.Get(ctx, mBlob.ObjectKey)
	if err != nil {
		t.Fatalf("read m blob: %v", err)
	}
	mImg, format, err := image.Decode(bytes.NewReader(mBytes))
	if err != nil {
		t.Fatalf("decode m png: %v", err)
	}
	if format != "png" || mImg.Bounds().Dx() != 320 || mImg.Bounds().Dy() != 106 {
		t.Fatalf("m rendition = %s %dx%d, want png 320x106", format, mImg.Bounds().Dx(), mImg.Bounds().Dy())
	}
	if _, _, _, a := mImg.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("corner alpha = %d, want transparent", a>>8)
	}
	if _, _, _, a := mImg.At(160, 53).RGBA(); a == 0 || a == 0xffff {
		t.Fatalf("center alpha = %d, want semi-transparent", a>>8)
	}
	xBlob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:y", photo.ID))
	if err != nil || !found {
		t.Fatalf("x blob found=%v err=%v", found, err)
	}
	xBytes, err := blobs.Get(ctx, xBlob.ObjectKey)
	if err != nil || !bytes.Equal(xBytes, data) {
		t.Fatalf("x blob != original png (err=%v)", err)
	}
}

// photoThumbPutCounter 统计 Put 次数，用于断言回填只生成一次缩略图。
type photoThumbPutCounter struct {
	*LocalFS
	mu   sync.Mutex
	puts int
}

func (c *photoThumbPutCounter) Put(ctx context.Context, data []byte) (string, error) {
	c.mu.Lock()
	c.puts++
	c.mu.Unlock()
	return c.LocalFS.Put(ctx, data)
}

func (c *photoThumbPutCounter) putCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.puts
}

func TestGetFileLazilyBackfillsLegacySharedPhotoThumbnail(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	local, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	data := testJPEG(t, 1000, 750)
	originalKey, err := local.Put(ctx, data)
	if err != nil {
		t.Fatalf("seed original blob: %v", err)
	}
	const photoID = int64(777001)
	for _, sizeType := range []string{"m", "x"} {
		if err := media.PutFileBlob(ctx, domain.FileBlob{
			LocationKey: fmt.Sprintf("photo:%d:%s", photoID, sizeType),
			Backend:     domain.MediaBackend(local.Name()),
			ObjectKey:   originalKey,
			Size:        int64(len(data)),
			MimeType:    "image/jpeg",
		}); err != nil {
			t.Fatalf("seed %s blob: %v", sizeType, err)
		}
	}
	if err := media.PutPhoto(ctx, domain.Photo{
		ID:         photoID,
		AccessHash: 42,
		DCID:       2,
		Sizes: []domain.PhotoSize{
			{Kind: domain.PhotoSizeKindDefault, Type: "m", W: 320, H: 240, Size: len(data)},
			{Kind: domain.PhotoSizeKindDefault, Type: "x", W: 1000, H: 750, Size: len(data)},
		},
	}); err != nil {
		t.Fatalf("seed photo: %v", err)
	}
	counter := &photoThumbPutCounter{LocalFS: local}
	svc := NewService(media, counter, 2, WithVideoThumbnailer(nil))
	key := fmt.Sprintf("photo:%d:m", photoID)

	chunk, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{LocationKey: key, Limit: 1 << 20})
	if err != nil || !found {
		t.Fatalf("GetFile m found=%v err=%v", found, err)
	}
	if chunk.MimeType != "image/jpeg" || chunk.Total != int64(len(chunk.Bytes)) {
		t.Fatalf("backfilled chunk mime=%q total=%d bytes=%d", chunk.MimeType, chunk.Total, len(chunk.Bytes))
	}
	img, _, err := image.Decode(bytes.NewReader(chunk.Bytes))
	if err != nil {
		t.Fatalf("decode backfilled thumb: %v", err)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 240 {
		t.Fatalf("backfilled thumb = %dx%d, want 320x240", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if chunk.Total*3 > int64(len(data)) {
		t.Fatalf("backfilled thumb=%d bytes not much smaller than original=%d", chunk.Total, len(data))
	}
	if counter.putCount() != 1 {
		t.Fatalf("Put calls = %d, want 1 rendition write", counter.putCount())
	}

	updated, found, err := media.GetFileBlob(ctx, key)
	if err != nil || !found {
		t.Fatalf("updated blob found=%v err=%v", found, err)
	}
	if updated.ObjectKey == originalKey || updated.Size != chunk.Total || updated.MimeType != "image/jpeg" {
		t.Fatalf("blob row not updated: %+v (original key %s)", updated, originalKey)
	}
	stored, err := local.Get(ctx, updated.ObjectKey)
	if err != nil || !bytes.Equal(stored, chunk.Bytes) {
		t.Fatalf("stored rendition mismatch err=%v", err)
	}
	updatedPhoto, found, err := media.GetPhoto(ctx, photoID)
	if err != nil || !found {
		t.Fatalf("photo found=%v err=%v", found, err)
	}
	for _, size := range updatedPhoto.Sizes {
		switch size.Type {
		case "m":
			if size.W != 320 || size.H != 240 || int64(size.Size) != chunk.Total {
				t.Fatalf("photo m size after backfill = %+v, want 320x240 size=%d", size, chunk.Total)
			}
		case "x":
			if size.Size != len(data) {
				t.Fatalf("photo x size changed to %d, want %d", size.Size, len(data))
			}
		}
	}

	// 第二次请求不得重新生成。
	again, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{LocationKey: key, Limit: 1 << 20})
	if err != nil || !found {
		t.Fatalf("second GetFile m found=%v err=%v", found, err)
	}
	if !bytes.Equal(again.Bytes, chunk.Bytes) || again.Total != chunk.Total {
		t.Fatalf("second GetFile changed bytes/total")
	}
	if counter.putCount() != 1 {
		t.Fatalf("second GetFile regenerated thumb: Put calls = %d, want 1", counter.putCount())
	}

	// 新尺寸下的小分块读取必须返回正确的 offset/limit 切片与总大小。
	offsetChunk, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{LocationKey: key, Offset: 10, Limit: 20})
	if err != nil || !found {
		t.Fatalf("offset GetFile found=%v err=%v", found, err)
	}
	want := chunk.Bytes[10:30]
	if !bytes.Equal(offsetChunk.Bytes, want) || offsetChunk.Total != chunk.Total {
		t.Fatalf("offset chunk mismatch: len=%d total=%d, want len=20 total=%d", len(offsetChunk.Bytes), offsetChunk.Total, chunk.Total)
	}

	// 'x' 尺寸仍返回原图字节，且不会被替换。
	xChunk, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{LocationKey: fmt.Sprintf("photo:%d:x", photoID), Limit: 1 << 20})
	if err != nil || !found {
		t.Fatalf("GetFile x found=%v err=%v", found, err)
	}
	if !bytes.Equal(xChunk.Bytes, data) || xChunk.Total != int64(len(data)) {
		t.Fatalf("x chunk len=%d total=%d, want original %d", len(xChunk.Bytes), xChunk.Total, len(data))
	}
	xBlob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:x", photoID))
	if err != nil || !found || xBlob.ObjectKey != originalKey {
		t.Fatalf("x blob row changed: %+v found=%v err=%v", xBlob, found, err)
	}
}

func TestGetFileBackfillConcurrentRequestsServeValidBytes(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	local, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	data := testJPEG(t, 1000, 750)
	originalKey, err := local.Put(ctx, data)
	if err != nil {
		t.Fatalf("seed original blob: %v", err)
	}
	const photoID = int64(777002)
	for _, sizeType := range []string{"m", "x"} {
		if err := media.PutFileBlob(ctx, domain.FileBlob{
			LocationKey: fmt.Sprintf("photo:%d:%s", photoID, sizeType),
			Backend:     domain.MediaBackend(local.Name()),
			ObjectKey:   originalKey,
			Size:        int64(len(data)),
			MimeType:    "image/jpeg",
		}); err != nil {
			t.Fatalf("seed %s blob: %v", sizeType, err)
		}
	}
	if err := media.PutPhoto(ctx, domain.Photo{
		ID:   photoID,
		DCID: 2,
		Sizes: []domain.PhotoSize{
			{Kind: domain.PhotoSizeKindDefault, Type: "m", W: 320, H: 240, Size: len(data)},
			{Kind: domain.PhotoSizeKindDefault, Type: "x", W: 1000, H: 750, Size: len(data)},
		},
	}); err != nil {
		t.Fatalf("seed photo: %v", err)
	}
	svc := NewService(media, local, 2, WithVideoThumbnailer(nil))
	key := fmt.Sprintf("photo:%d:m", photoID)

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	totals := make(chan int64, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			chunk, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{LocationKey: key, Limit: 1 << 20})
			if err != nil || !found {
				errs <- fmt.Errorf("GetFile found=%v err=%v", found, err)
				return
			}
			img, _, derr := image.Decode(bytes.NewReader(chunk.Bytes))
			if derr != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 240 {
				errs <- fmt.Errorf("bad rendition err=%v dims=%dx%d", derr, img.Bounds().Dx(), img.Bounds().Dy())
				return
			}
			totals <- chunk.Total
		}()
	}
	wg.Wait()
	close(errs)
	close(totals)
	for err := range errs {
		t.Fatalf("concurrent GetFile: %v", err)
	}
	var first int64 = -1
	for total := range totals {
		if first == -1 {
			first = total
			continue
		}
		if total != first {
			t.Fatalf("concurrent totals disagree: %d vs %d", total, first)
		}
	}
	blob, found, err := media.GetFileBlob(ctx, key)
	if err != nil || !found || blob.ObjectKey == originalKey || blob.Size != first {
		t.Fatalf("blob row after concurrent backfill = %+v found=%v err=%v", blob, found, err)
	}
}

func TestGetFileDoesNotBackfillAvatarSizes(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	svc := NewService(media, blobs, 2, WithVideoThumbnailer(nil))
	avatar, err := svc.CreateAvatarFromBytes(ctx, testJPEG(t, 640, 480), 10)
	if err != nil {
		t.Fatalf("CreateAvatarFromBytes: %v", err)
	}
	before := map[string]domain.FileBlob{}
	for _, sizeType := range []string{"s", "a", "c"} {
		blob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:%s", avatar.ID, sizeType))
		if err != nil || !found {
			t.Fatalf("avatar %s blob found=%v err=%v", sizeType, found, err)
		}
		before[sizeType] = blob
	}
	for _, sizeType := range []string{"s", "a", "c"} {
		if _, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{
			LocationKey: fmt.Sprintf("photo:%d:%s", avatar.ID, sizeType),
			Limit:       1 << 20,
		}); err != nil || !found {
			t.Fatalf("GetFile avatar %s found=%v err=%v", sizeType, found, err)
		}
		after, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:%s", avatar.ID, sizeType))
		if err != nil || !found || after.ObjectKey != before[sizeType].ObjectKey || after.Size != before[sizeType].Size {
			t.Fatalf("avatar %s blob changed: before=%+v after=%+v err=%v", sizeType, before[sizeType], after, err)
		}
	}
	photo, found, err := media.GetPhoto(ctx, avatar.ID)
	if err != nil || !found {
		t.Fatalf("avatar photo found=%v err=%v", found, err)
	}
	for _, size := range photo.Sizes {
		if size.Type == "c" && int64(size.Size) != before["c"].Size {
			t.Fatalf("avatar c advertised size changed: %d != %d", size.Size, before["c"].Size)
		}
	}
}

// 确认旧式 m/x 共享小原图（原图已 ≤320）时不会被无谓改写。
func TestGetFileKeepsLegacySharedSmallPhotoThumbnail(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	local, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	data := testJPEG(t, 200, 150)
	originalKey, err := local.Put(ctx, data)
	if err != nil {
		t.Fatalf("seed original blob: %v", err)
	}
	const photoID = int64(777003)
	for _, sizeType := range []string{"m", "x"} {
		if err := media.PutFileBlob(ctx, domain.FileBlob{
			LocationKey: fmt.Sprintf("photo:%d:%s", photoID, sizeType),
			Backend:     domain.MediaBackend(local.Name()),
			ObjectKey:   originalKey,
			Size:        int64(len(data)),
			MimeType:    "image/jpeg",
		}); err != nil {
			t.Fatalf("seed %s blob: %v", sizeType, err)
		}
	}
	if err := media.PutPhoto(ctx, domain.Photo{
		ID:   photoID,
		DCID: 2,
		Sizes: []domain.PhotoSize{
			{Kind: domain.PhotoSizeKindDefault, Type: "m", W: 200, H: 150, Size: len(data)},
			{Kind: domain.PhotoSizeKindDefault, Type: "x", W: 200, H: 150, Size: len(data)},
		},
	}); err != nil {
		t.Fatalf("seed photo: %v", err)
	}
	counter := &photoThumbPutCounter{LocalFS: local}
	svc := NewService(media, counter, 2, WithVideoThumbnailer(nil))
	chunk, found, err := svc.GetFile(ctx, domain.FileDownloadRequest{
		LocationKey: fmt.Sprintf("photo:%d:m", photoID),
		Limit:       1 << 20,
	})
	if err != nil || !found {
		t.Fatalf("GetFile m found=%v err=%v", found, err)
	}
	if !bytes.Equal(chunk.Bytes, data) || counter.putCount() != 0 {
		t.Fatalf("small original was rewritten: bytes=%d puts=%d", len(chunk.Bytes), counter.putCount())
	}
	blob, found, err := media.GetFileBlob(ctx, fmt.Sprintf("photo:%d:m", photoID))
	if err != nil || !found || blob.ObjectKey != originalKey {
		t.Fatalf("m blob changed: %+v found=%v err=%v", blob, found, err)
	}
}
