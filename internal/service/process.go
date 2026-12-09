package service

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DulanDev/GoImager/internal/config"
	"github.com/disintegration/imaging"
)

type ProcessParams struct {
	Src    string
	W      int
	H      int
	Mode   string
	Format string
	Q      int
	Blur   float64
	Sharp  float64
	Rotate int
	Flip   string
}

func Process(p ProcessParams, cfg config.Config, client *http.Client) ([]byte, string, error) {
	if p.Src == "" {
		return nil, "", &ErrInvalid{Code: "MISSING_SRC", Message: "src param is required"}
	}
	u, err := url.Parse(p.Src)
	if err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_SRC", Message: "src must be a valid URL"}
	}
	if !cfg.IsAllowedURL(u) {
		return nil, "", &ErrInvalid{Code: "DOMAIN_NOT_ALLOWED", Message: "src host not in allowlist"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, "", &ErrInvalid{Code: "INVALID_SRC", Message: "src must use http or https"}
	}

	if client == nil {
		client = NewSafeHTTPClient(cfg, 20*time.Second)
	}
	resp, err := client.Get(p.Src)
	if err != nil {
		slog.Default().Debug("src fetch failed", "src", p.Src, "err", err)
		return nil, "", &ErrInvalid{Code: "SRC_FETCH_FAILED", Message: "failed to fetch source image"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slog.Default().Debug("src fetch non-200", "src", p.Src, "status", resp.StatusCode)
		return nil, "", &ErrInvalid{Code: "SRC_FETCH_FAILED", Message: "failed to fetch source image"}
	}

	limit := MaxFileSizeBytes(cfg.Server.MaxFileSizeMB)
	if resp.ContentLength > limit {
		return nil, "", errSrcTooLarge(limit)
	}
	var body bytes.Buffer
	if _, err := io.Copy(&body, io.LimitReader(resp.Body, limit+1)); err != nil {
		slog.Default().Debug("src read truncated", "src", p.Src, "err", err)
		return nil, "", &ErrInvalid{Code: "SRC_FETCH_FAILED", Message: "failed to fetch source image"}
	}
	if int64(body.Len()) > limit {
		return nil, "", errSrcTooLarge(limit)
	}

	img, inFormat, err := Decode(&body)
	if err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_IMAGE", Message: "could not decode src image"}
	}

	out := applyTransforms(img, p)

	fmtArg := p.Format
	if strings.TrimSpace(fmtArg) == "" {
		fmtArg = inFormat
	}
	if fmtArg, err = NormalizeFormat(fmtArg); err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_FORMAT", Message: err.Error()}
	}

	return Encode(out, fmtArg, EffectiveQuality(p.Q, cfg.Quality.Default), cfg.Optimizer)
}

func errSrcTooLarge(limit int64) error {
	return &ErrInvalid{Code: "SRC_TOO_LARGE", Message: fmt.Sprintf("src image exceeds max file size of %d MB", limit>>20)}
}

func applyTransforms(img image.Image, p ProcessParams) image.Image {
	out := img

	if p.W > 0 || p.H > 0 {
		var w, h int
		if p.W > 0 {
			w = p.W
		}
		if p.H > 0 {
			h = p.H
		}
		if w > MaxDimCap {
			w = MaxDimCap
		}
		if h > MaxDimCap {
			h = MaxDimCap
		}
		switch strings.ToLower(strings.TrimSpace(p.Mode)) {
		case "", "fit":
			out = imaging.Fit(out, w, h, imaging.Lanczos)
		case "fill":
			out = imaging.Fill(out, w, h, imaging.Center, imaging.Lanczos)
		case "stretch":
			out = imaging.Resize(out, w, h, imaging.Lanczos)
		}
	}

	if p.Rotate == 90 || p.Rotate == 180 || p.Rotate == 270 {
		out = imaging.Rotate(out, float64(p.Rotate), color.Black)
	}

	switch strings.ToLower(strings.TrimSpace(p.Flip)) {
	case "h":
		out = imaging.FlipH(out)
	case "v":
		out = imaging.FlipV(out)
	}

	if p.Blur > 0 {
		out = imaging.Blur(out, p.Blur)
	}
	if p.Sharp > 0 {
		out = imaging.Sharpen(out, p.Sharp)
	}

	return out
}
