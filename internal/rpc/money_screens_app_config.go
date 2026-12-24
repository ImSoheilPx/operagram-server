package rpc

import (
	"bytes"
	"encoding/json"
	"hash/crc32"
	"strconv"

	"telesrv/internal/domain"
)

// money-screens: app config keys that follow the crypto Stars checkout,
// which the admin panel turns on and off at runtime (no restart), so they
// are laid over the cached help config on every help.getAppConfig.
//
//   - stars_usd_sell_rate_x1000: USD cents per 1000 Stars (desktop divides by
//     1000 for cents per Star; Web K computes usd = rate/1000 * stars/100).
//     Taken from the package with the lowest price per Star. Web K shows
//     "$NaN" without it. While the crypto checkout has no provider switched
//     on, the built-in dev packages are what the money screens sell, so the
//     rate comes from those instead of being left out.
//   - stars_gifts_enabled: gifting Stars to another user
//     (inputStorePaymentStarsGift) goes through the same checkout, so it is
//     true while crypto top-up is on, and also while the dev packages are
//     sold (OperaGram's default self-hosted setup).
//
// stars_usd_withdraw_rate_x1000 is deliberately never sent: clients use it
// only for "you will receive about $X" estimates for creators, and this
// server has no Stars withdrawal, so any value would promise a payout that
// does not exist. Clients keep their built-in defaults.
const (
	appConfigStarsSellRateKey     = "stars_usd_sell_rate_x1000"
	appConfigStarsGiftsEnabledKey = "stars_gifts_enabled"
)

// starsSellRateFromPackages returns USD cents per 1000 Stars of the cheapest
// package per Star (rounded, at least 1), or 0 when there is no package.
func starsSellRateFromPackages(packages [][2]int64) int64 {
	var bestStars, bestCents int64
	for _, p := range packages {
		stars, cents := p[0], p[1]
		if stars <= 0 || cents <= 0 {
			continue
		}
		// p is cheaper per Star when p.cents/p.stars < best.cents/best.stars.
		if bestStars == 0 || cents*bestStars < bestCents*stars {
			bestStars, bestCents = stars, cents
		}
	}
	if bestStars == 0 {
		return 0
	}
	rate := (bestCents*1000*2 + bestStars) / (2 * bestStars)
	if rate < 1 {
		rate = 1
	}
	return rate
}

// starsSellRateX1000 returns USD cents per 1000 Stars of the cheapest package
// per Star (rounded, at least 1), or 0 when there is no package.
func starsSellRateX1000(svc CryptoTopupService) int64 {
	if svc == nil {
		return 0
	}
	pkgs := svc.Packages()
	pairs := make([][2]int64, 0, len(pkgs))
	for _, p := range pkgs {
		pairs = append(pairs, [2]int64{p.Stars, p.USDCents})
	}
	return starsSellRateFromPackages(pairs)
}

// devStarsSellRateX1000 is starsSellRateX1000 over the built-in dev packages
// (devStarsTopupOptions) that OperaGram sells when no crypto provider is on.
func devStarsSellRateX1000() int64 {
	opts := devStarsTopupOptions()
	pairs := make([][2]int64, 0, len(opts))
	for _, o := range opts {
		pairs = append(pairs, [2]int64{o.Stars, o.Amount})
	}
	return starsSellRateFromPackages(pairs)
}

// withCryptoStarsAppConfig lays the crypto checkout keys over cfg. Without a
// crypto service (tests, dev servers) cfg is returned unchanged. A service
// that is wired but has no provider switched on falls back to the built-in
// dev packages, which the Top Up and Gift Stars screens still sell. When the
// keys change the content, the hash moves by an offset derived from them, so
// cached clients refetch when the admin turns crypto payments on or off or
// changes the packages.
func withCryptoStarsAppConfig(cfg domain.AppConfig, svc CryptoTopupService) domain.AppConfig {
	if svc == nil {
		return cfg
	}
	values := make(map[string]json.RawMessage)
	if err := json.Unmarshal(cfg.JSON, &values); err != nil {
		return cfg
	}
	enabled := svc.Enabled()
	rate := int64(0)
	if enabled {
		rate = starsSellRateX1000(svc)
	} else if devRate := devStarsSellRateX1000(); devRate > 0 {
		rate = devRate
		enabled = true
	}
	delete(values, appConfigStarsSellRateKey)
	if rate > 0 {
		values[appConfigStarsSellRateKey] = json.RawMessage(strconv.FormatInt(rate, 10))
	}
	values[appConfigStarsGiftsEnabledKey] = json.RawMessage(strconv.FormatBool(enabled))
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(values); err != nil {
		return cfg
	}
	signature := strconv.FormatBool(enabled) + ";" + strconv.FormatInt(rate, 10)
	hash := int((int64(cfg.Hash) + 8000009 + int64(crc32.ChecksumIEEE([]byte(signature))&0x3fffff)) & 0x7fffffff)
	if hash == 0 || hash == cfg.Hash {
		hash = cfg.Hash + 1
	}
	return domain.AppConfig{Client: cfg.Client, Hash: hash, JSON: bytes.TrimRight(body.Bytes(), "\n")}
}
