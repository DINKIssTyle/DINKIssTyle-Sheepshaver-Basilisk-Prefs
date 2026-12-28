/*
 *  video_shader.h - Cross-platform OpenGL Shader support for SDL2 video
 *  (Linux, macOS, Windows)
 *
 *  Basilisk II / SheepShaver (C) 1997-2008 Christian Bauer
 *  Cross-platform shader integration (C) 2026 DINKIssTyle
 *
 *  This program is free software; you can redistribute it and/or modify
 *  it under the terms of the GNU General Public License as published by
 *  the Free Software Foundation; either version 2 of the License, or
 *  (at your option) any later version.
 */

#ifndef VIDEO_SHADER_H
#define VIDEO_SHADER_H

#include "sysdeps.h"
#include <SDL.h>

// Initialize shader system
// Returns true on success
bool video_shader_init(void);

// Apply shader and render texture to window
// texture: The source texture containing the emulator framebuffer
// width/height: Dimensions of the source texture
void video_shader_render(SDL_Texture *texture, int width, int height,
                         SDL_Window *window);

// Check if shaders are enabled and working
bool video_shader_is_enabled(void);

// Reload shader files and parameters from prefs
void video_shader_reload(void);

#endif
