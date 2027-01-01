// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package lucx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const GeodataCron = "0 4 * * *"

type GeodataAsset struct {
	URL  string `json:"url"`
	File string `json:"file"`
}

var GeodataAssets = []GeodataAsset{
	{"https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geoip.dat", "geoip.dat"},
	{"https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geosite.dat", "geosite.dat"},
	{"https://github.com/FDeghy/Iran-v2ray-rules/releases/latest/download/geoip.dat", "geoip_IR.dat"},
	{"https://github.com/FDeghy/Iran-v2ray-rules/releases/latest/download/geosite.dat", "geosite_IR.dat"},
	{"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geoip.dat", "geoip_RU.dat"},
	{"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geosite.dat", "geosite_RU.dat"},
	// RoscomVPN custom geo (RKN geoblock lists)
	{"https://github.com/hydraponique/roscomvpn-geoip/releases/latest/download/geoip.dat", "geoip_ROSCOM.dat"},
	{"https://github.com/hydraponique/roscomvpn-geosite/releases/latest/download/geosite.dat", "geosite_ROSCOM.dat"},
	// Geo-Aggregator (Ground-Zerro) — RU blocklist aggregate, published on main
	{"https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/geodat/geoip_GA.dat", "geoip_GA.dat"},
	{"https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/geodat/geosite_GA.dat", "geosite_GA.dat"},
}

func geodataAssetMaps() []map[string]any {
	out := make([]map[string]any, 0, len(GeodataAssets))
	for _, a := range GeodataAssets {
		out = append(out, map[string]any{"url": a.URL, "file": a.File})
	}
	return out
}

func loyalsoldierPairOnly(assets []any) bool {
	if len(assets) != 2 {
		return false
	}
	files := map[string]string{}
	for _, raw := range assets {
		obj, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		file, _ := obj["file"].(string)
		url, _ := obj["url"].(string)
		if file == "" || !strings.Contains(url, "Loyalsoldier/v2ray-rules-dat") {
			return false
		}
		files[file] = url
	}
	_, ip := files["geoip.dat"]
	_, site := files["geosite.dat"]
	return ip && site
}

func ApplyGeodata(raw string) (string, bool, error) {
	if strings.TrimSpace(raw) == "" {
		return raw, false, nil
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return raw, false, err
	}
	geo, _ := cfg["geodata"].(map[string]any)
	if geo == nil {
		cfg["geodata"] = map[string]any{
			"assets": geodataAssetMaps(),
			"cron":   GeodataCron,
		}
		out, err := json.MarshalIndent(cfg, "", "  ")
		return string(out) + "\n", true, err
	}
	assets, _ := geo["assets"].([]any)
	if len(assets) == 0 {
		geo["assets"] = geodataAssetMaps()
		if cron, _ := geo["cron"].(string); strings.TrimSpace(cron) == "" {
			geo["cron"] = GeodataCron
		}
		cfg["geodata"] = geo
		out, err := json.MarshalIndent(cfg, "", "  ")
		return string(out) + "\n", true, err
	}
	if !loyalsoldierPairOnly(assets) {
		return raw, false, nil
	}
	have := map[string]struct{}{}
	for _, rawAsset := range assets {
		obj, ok := rawAsset.(map[string]any)
		if !ok {
			continue
		}
		file, _ := obj["file"].(string)
		if file != "" {
			have[file] = struct{}{}
		}
	}
	changed := false
	for _, extra := range GeodataAssets[2:] {
		if _, ok := have[extra.File]; ok {
			continue
		}
		assets = append(assets, map[string]any{"url": extra.URL, "file": extra.File})
		changed = true
	}
	if !changed {
		return raw, false, nil
	}
	geo["assets"] = assets
	cfg["geodata"] = geo
	out, err := json.MarshalIndent(cfg, "", "  ")
	return string(out) + "\n", true, err
}

// PruneMissingStockGeodata drops stock-listed geodata assets whose files are
// missing on disk from the built config: a stock entry whose fetch failed
// (blocked host, slow link - lucx.305 GA report) must not keep the core down
// under upstream's geofile gate. Entries the operator or a scheduled template
// declared stay untouched - upstream refuses those while downloading.
// Invalid input passes through untouched.
func PruneMissingStockGeodata(raw []byte, binFolder string) []byte {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "" {
		return raw
	}
	var geo map[string]any
	if err := json.Unmarshal(raw, &geo); err != nil {
		return raw
	}
	assets, ok := geo["assets"].([]any)
	if !ok {
		return raw
	}
	stockFiles := make(map[string]string, len(GeodataAssets))
	for _, a := range GeodataAssets {
		stockFiles[a.URL] = a.File
	}
	kept := make([]any, 0, len(assets))
	for _, item := range assets {
		obj, ok := item.(map[string]any)
		if !ok {
			kept = append(kept, item)
			continue
		}
		url, _ := obj["url"].(string)
		file, _ := obj["file"].(string)
		// Normalize legacy chocolate4u Iran-v2ray-rules URLs to current FDeghy stock URLs.
		stockURL := strings.Replace(url, "https://github.com/chocolate4u/Iran-v2ray-rules/", "https://github.com/FDeghy/Iran-v2ray-rules/", 1)
		if stockFile, stock := stockFiles[stockURL]; stock && stockFile == file && file != "" {
			if st, err := os.Stat(filepath.Join(binFolder, file)); err != nil || st.IsDir() || st.Size() == 0 {
				continue
			}
		}
		kept = append(kept, item)
	}
	if len(kept) == len(assets) {
		return raw
	}
	geo["assets"] = kept
	out, err := json.Marshal(geo)
	if err != nil {
		return raw
	}
	return out
}
