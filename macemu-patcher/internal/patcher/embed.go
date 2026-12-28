package patcher

import "embed"

//go:embed embed/video_shader.h embed/video_shader.cpp embed/clip_sdl.cpp embed/clip_ss_sdl.cpp embed/shaders/*.glsl
var EmbeddedAssets embed.FS

func readEmbedded(name string) (string, error) {
	b, err := EmbeddedAssets.ReadFile(name)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
