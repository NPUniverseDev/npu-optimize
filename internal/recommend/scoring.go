package recommend

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type CandidateScore struct {
	NumParameters int64
	ArchTier      string
	QuantName     string
	ArchScore     float64
	ParamScore    float64
	QuantScore    float64
	ContextScore  float64
	MTPBonus      float64
	Total         float64
}

func scoreModel(numParams int64, archTier ArchTier, quantQuality float64,
	position int, createdAt time.Time, ctxLen int, isMTP bool) CandidateScore {

	archScore := archTier.Score()

	// Parameter score: log-scale normalized, cap at 1.0
	// log(1 + params) / log(1 + 405e9) → 7B=0.49, 70B=0.66, 405B=1.0
	paramScore := math.Log(float64(numParams)+1) / math.Log(406e9)
	if paramScore > 1.0 {
		paramScore = 1.0
	}
	if paramScore < 0 {
		paramScore = 0
	}

	// Context score: normalize by 128K
	ctxScore := math.Min(float64(ctxLen)/131072.0, 1.0)

	// MTP bonus
	var mtpBonus float64
	if isMTP {
		mtpBonus = 0.05
	}

	// Position score (proxy for popularity): position 1 → 1.0, position 200 → 0.0
	popScore := 1.0 - math.Min(float64(position-1)/199.0, 1.0)

	total := archScore*0.35 +
		paramScore*0.25 +
		quantQuality*0.15 +
		popScore*0.10 +
		ctxScore*0.10 +
		mtpBonus*0.05

	return CandidateScore{
		NumParameters: numParams,
		ArchTier:      archTier.String(),
		QuantName:     "",
		ArchScore:     archScore,
		ParamScore:    paramScore,
		QuantScore:    quantQuality,
		ContextScore:  ctxScore,
		MTPBonus:      mtpBonus,
		Total:         total,
	}
}

// parseParamCountString convierte "33.4B"/"0.6B"/"7M" del catálogo a parámetros.
func parseParamCountString(s string) int64 {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0
	}
	mult := float64(1)
	switch {
	case strings.HasSuffix(s, "b"):
		mult = 1e9
		s = strings.TrimSuffix(s, "b")
	case strings.HasSuffix(s, "m"):
		mult = 1e6
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "g"):
		mult = 1e9
		s = strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "k"):
		mult = 1e3
		s = strings.TrimSuffix(s, "k")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int64(v * mult)
}

func paramRange(memoryMB int64) string {
	maxB := memoryMB * 2048 / 1_000_000
	if maxB < 3 {
		maxB = 3
	}
	if maxB > 1000 {
		maxB = 1000
	}
	minB := maxB / 4
	if minB < 3 {
		minB = 3
	}
	return fmt.Sprintf("min:%dB,max:%dB", minB, maxB)
}
