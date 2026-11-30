package config

import "net/url"

func (c Config) IsAllowed(host string) bool {
	for _, a := range c.Allowed {
		if a == "*" {
			return true
		}
		if a == host {
			return true
		}
	}
	return false
}

func (c Config) IsAllowedURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	return c.IsAllowed(u.Hostname())
}
