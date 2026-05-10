package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/gaikwadyash905/OFiles/internal/config"
)

var (
	iconRasterCache        = make(map[string]string)
	iconCacheDir           string
	iconConverter          svgConverterSpec
	iconOnce               sync.Once
	cacheDirOnce           sync.Once
	defaultFolderIconGlyph = ""
	defaultFileIconGlyph   = ""
	folderIconGlyph        = defaultFolderIconGlyph
	fileIconGlyph          = defaultFileIconGlyph
)

var (
	baseIconRasterSize = 64
	iconRasterSize     = baseIconRasterSize
)

var defaultNameIconGlyphs = map[string]string{
	"dockerfile": "",
	"gitignore":  "",
	"license":    "",
	"makefile":   "",
	"readme":     "",
	"go.mod":     "",
	"go.sum":     "",
}

var defaultExtIconGlyphs = map[string]string{
	"c":    "",
	"cpp":  "",
	"css":  "",
	"go":   "",
	"h":    "",
	"html": "",
	"java": "",
	"js":   "",
	"json": "",
	"jsx":  "",
	"less": "",
	"lua":  "",
	"md":   "",
	"mod":  "",
	"py":   "",
	"rb":   "",
	"rs":   "",
	"scss": "",
	"sh":   "",
	"sum":  "",
	"toml": "",
	"ts":   "",
	"tsx":  "",
	"vue":  "",
	"xml":  "",
	"yaml": "",
	"yml":  "",
	"png":  "",
	"jpg":  "",
	"jpeg": "",
	"gif":  "",
	"webp": "",
	"svg":  "",
}

var nameIconGlyphs = cloneGlyphMap(defaultNameIconGlyphs)
var extIconGlyphs = cloneGlyphMap(defaultExtIconGlyphs)

type svgConverterSpec struct {
	path string
	kind string
}

func IconFor(name string, isDir bool) string {
	if isDir {
		return folderIconGlyph
	}
	nameLower := strings.ToLower(name)
	if glyph, ok := nameIconGlyphs[nameLower]; ok {
		return glyph
	}
	ext := strings.TrimPrefix(filepath.Ext(nameLower), ".")
	if glyph, ok := extIconGlyphs[ext]; ok {
		return glyph
	}
	return fileIconGlyph
}

func ApplyIconPack(pack config.IconPackConfig) {
	folderIconGlyph = fallbackString(pack.Folder, defaultFolderIconGlyph)
	fileIconGlyph = fallbackString(pack.File, defaultFileIconGlyph)
	nameIconGlyphs = cloneGlyphMap(defaultNameIconGlyphs)
	for name, glyph := range pack.Names {
		if strings.TrimSpace(glyph) == "" {
			continue
		}
		nameIconGlyphs[strings.ToLower(name)] = glyph
	}
	extIconGlyphs = cloneGlyphMap(defaultExtIconGlyphs)
	for ext, glyph := range pack.Exts {
		if strings.TrimSpace(glyph) == "" {
			continue
		}
		extIconGlyphs[strings.ToLower(ext)] = glyph
	}
}

func cloneGlyphMap(src map[string]string) map[string]string {
	clone := make(map[string]string, len(src))
	for key, value := range src {
		clone[key] = value
	}
	return clone
}

func getSvgConverter() svgConverterSpec {
	iconOnce.Do(func() {
		if p, err := exec.LookPath("rsvg-convert"); err == nil {
			iconConverter = svgConverterSpec{path: p, kind: "rsvg"}
			return
		}
		if p, err := exec.LookPath("magick"); err == nil {
			iconConverter = svgConverterSpec{path: p, kind: "magick"}
			return
		}
		if p, err := exec.LookPath("convert"); err == nil {
			iconConverter = svgConverterSpec{path: p, kind: "convert"}
			return
		}
	})
	return iconConverter
}

func getIconCacheDir() string {
	cacheDirOnce.Do(func() {
		base, err := os.UserCacheDir()
		if err != nil {
			return
		}
		dir := filepath.Join(base, "ofiles", "icons")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
		iconCacheDir = dir
	})
	return iconCacheDir
}

func rasterizeSvg(svgPath string) string {
	if svgPath == "" {
		return ""
	}
	if cached, ok := iconRasterCache[svgPath]; ok {
		return cached
	}
	converter := getSvgConverter()
	if converter.path == "" {
		return ""
	}
	cacheDir := getIconCacheDir()
	if cacheDir == "" {
		return ""
	}

	svgInfo, err := os.Stat(svgPath)
	if err != nil {
		return ""
	}

	base := strings.TrimSuffix(filepath.Base(svgPath), filepath.Ext(svgPath))
	pngPath := filepath.Join(cacheDir, fmt.Sprintf("%s-%d.png", base, iconRasterSize))
	if pngInfo, err := os.Stat(pngPath); err == nil {
		if !pngInfo.ModTime().Before(svgInfo.ModTime()) {
			iconRasterCache[svgPath] = pngPath
			return pngPath
		}
	}

	var cmd *exec.Cmd
	resize := fmt.Sprintf("%dx%d", iconRasterSize, iconRasterSize)
	switch converter.kind {
	case "rsvg":
		cmd = exec.Command(converter.path, "-w", strconv.Itoa(iconRasterSize), "-h", strconv.Itoa(iconRasterSize), "-o", pngPath, svgPath)
	case "magick", "convert":
		cmd = exec.Command(converter.path, svgPath, "-background", "none", "-resize", resize, pngPath)
	default:
		return ""
	}

	if err := cmd.Run(); err != nil {
		return ""
	}
	if _, err := os.Stat(pngPath); err != nil {
		return ""
	}
	iconRasterCache[svgPath] = pngPath
	return pngPath
}

// SetIconRasterSize updates the rasterization size used for SVG icons and
// clears the cache so icons will be re-rasterized at the new size.
func SetIconRasterSize(size int) {
	if size <= 0 {
		return
	}
	iconRasterSize = size
	// clear cached raster paths so new ones get generated
	iconRasterCache = make(map[string]string)
}
