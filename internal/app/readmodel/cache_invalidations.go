package readmodel

func InvalidateCollectiblePhoneFact(cache any, userID int64) {
	if userID == 0 {
		return
	}
	if invalidator, ok := cache.(interface{ InvalidateCollectiblePhoneFact(int64) }); ok {
		invalidator.InvalidateCollectiblePhoneFact(userID)
	}
}
