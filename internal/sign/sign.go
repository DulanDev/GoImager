package sign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
)

const Path = "/process"

func Canonical(q url.Values) string {
	clone := make(url.Values, len(q))
	for k, vs := range q {
		if k == "sig" {
			continue
		}
		clone[k] = vs
	}
	return Path + "?" + clone.Encode()
}

func Compute(key, canonical string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

func Valid(keys []string, canonical, provided string) bool {
	if provided == "" {
		return false
	}
	for _, k := range keys {
		if k == "" {
			continue
		}
		mac := hmac.New(sha256.New, []byte(k))
		mac.Write([]byte(canonical))
		computed := hex.EncodeToString(mac.Sum(nil))
		if hmac.Equal([]byte(computed), []byte(provided)) {
			return true
		}
	}
	return false
}
