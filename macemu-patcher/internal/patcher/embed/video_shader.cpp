/*
 *  video_shader.cpp - Cross-platform OpenGL Shader support for SDL2 video
 *  Supports Linux (OpenGL), macOS (OpenGL.framework), Windows (dynamic GL via SDL_GL_GetProcAddress)
 *
 *  Basilisk II / SheepShaver (C) 1997-2008 Christian Bauer
 *  Cross-platform shader integration (C) 2026 DINKIssTyle
 *
 *  This program is free software; you can redistribute it and/or modify
 *  it under the terms of the GNU General Public License as published by
 *  the Free Software Foundation; either version 2 of the License, or
 *  (at your option) any later version.
 */

#include "video_shader.h"
#include "prefs.h"
#include "sysdeps.h"
#include "user_strings.h"

#ifdef __APPLE__
#ifndef GL_SILENCE_DEPRECATION
#define GL_SILENCE_DEPRECATION
#endif
#include <SDL_opengl.h>
#include <SDL_opengl_glext.h>
#elif defined(_WIN32)
#include <SDL_opengl.h>
#include <SDL_opengl_glext.h>
#else
#ifndef GL_GLEXT_PROTOTYPES
#define GL_GLEXT_PROTOTYPES 1
#endif
#include <SDL_opengl.h>
#endif

#include <cstdio>
#include <fstream>
#include <iostream>
#include <map>
#include <sstream>
#include <string>
#include <vector>

#if defined(_WIN32) || defined(__APPLE__)
// Dynamic OpenGL 2.0 + FBO function pointers for Windows & macOS (zero external loader deps)
static PFNGLCREATESHADERPROC p_glCreateShader = nullptr;
static PFNGLSHADERSOURCEPROC p_glShaderSource = nullptr;
static PFNGLCOMPILESHADERPROC p_glCompileShader = nullptr;
static PFNGLGETSHADERIVPROC p_glGetShaderiv = nullptr;
static PFNGLGETSHADERINFOLOGPROC p_glGetShaderInfoLog = nullptr;
static PFNGLDELETESHADERPROC p_glDeleteShader = nullptr;
static PFNGLCREATEPROGRAMPROC p_glCreateProgram = nullptr;
static PFNGLATTACHSHADERPROC p_glAttachShader = nullptr;
static PFNGLBINDATTRIBLOCATIONPROC p_glBindAttribLocation = nullptr;
static PFNGLLINKPROGRAMPROC p_glLinkProgram = nullptr;
static PFNGLGETPROGRAMIVPROC p_glGetProgramiv = nullptr;
static PFNGLGETPROGRAMINFOLOGPROC p_glGetProgramInfoLog = nullptr;
static PFNGLDELETEPROGRAMPROC p_glDeleteProgram = nullptr;
static PFNGLGETUNIFORMLOCATIONPROC p_glGetUniformLocation = nullptr;
static PFNGLUSEPROGRAMPROC p_glUseProgram = nullptr;
static PFNGLUNIFORM1FPROC p_glUniform1f = nullptr;
static PFNGLUNIFORM1IPROC p_glUniform1i = nullptr;
static PFNGLUNIFORM2FPROC p_glUniform2f = nullptr;
static PFNGLUNIFORMMATRIX4FVPROC p_glUniformMatrix4fv = nullptr;
static PFNGLENABLEVERTEXATTRIBARRAYPROC p_glEnableVertexAttribArray = nullptr;
static PFNGLDISABLEVERTEXATTRIBARRAYPROC p_glDisableVertexAttribArray = nullptr;
static PFNGLVERTEXATTRIBPOINTERPROC p_glVertexAttribPointer = nullptr;
static PFNGLACTIVETEXTUREPROC p_glActiveTexture = nullptr;
static PFNGLGENFRAMEBUFFERSPROC p_glGenFramebuffers = nullptr;
static PFNGLBINDFRAMEBUFFERPROC p_glBindFramebuffer = nullptr;
static PFNGLFRAMEBUFFERTEXTURE2DPROC p_glFramebufferTexture2D = nullptr;
static PFNGLCHECKFRAMEBUFFERSTATUSPROC p_glCheckFramebufferStatus = nullptr;
static PFNGLDELETEFRAMEBUFFERSPROC p_glDeleteFramebuffers = nullptr;

static bool gl_funcs_loaded = false;

static bool load_gl_functions() {
  if (gl_funcs_loaded)
    return true;

  auto load = [](const char *name) -> void * {
    return SDL_GL_GetProcAddress(name);
  };

  p_glCreateShader = (PFNGLCREATESHADERPROC)load("glCreateShader");
  p_glShaderSource = (PFNGLSHADERSOURCEPROC)load("glShaderSource");
  p_glCompileShader = (PFNGLCOMPILESHADERPROC)load("glCompileShader");
  p_glGetShaderiv = (PFNGLGETSHADERIVPROC)load("glGetShaderiv");
  p_glGetShaderInfoLog = (PFNGLGETSHADERINFOLOGPROC)load("glGetShaderInfoLog");
  p_glDeleteShader = (PFNGLDELETESHADERPROC)load("glDeleteShader");
  p_glCreateProgram = (PFNGLCREATEPROGRAMPROC)load("glCreateProgram");
  p_glAttachShader = (PFNGLATTACHSHADERPROC)load("glAttachShader");
  p_glBindAttribLocation = (PFNGLBINDATTRIBLOCATIONPROC)load("glBindAttribLocation");
  p_glLinkProgram = (PFNGLLINKPROGRAMPROC)load("glLinkProgram");
  p_glGetProgramiv = (PFNGLGETPROGRAMIVPROC)load("glGetProgramiv");
  p_glGetProgramInfoLog = (PFNGLGETPROGRAMINFOLOGPROC)load("glGetProgramInfoLog");
  p_glDeleteProgram = (PFNGLDELETEPROGRAMPROC)load("glDeleteProgram");
  p_glGetUniformLocation = (PFNGLGETUNIFORMLOCATIONPROC)load("glGetUniformLocation");
  p_glUseProgram = (PFNGLUSEPROGRAMPROC)load("glUseProgram");
  p_glUniform1f = (PFNGLUNIFORM1FPROC)load("glUniform1f");
  p_glUniform1i = (PFNGLUNIFORM1IPROC)load("glUniform1i");
  p_glUniform2f = (PFNGLUNIFORM2FPROC)load("glUniform2f");
  p_glUniformMatrix4fv = (PFNGLUNIFORMMATRIX4FVPROC)load("glUniformMatrix4fv");
  p_glEnableVertexAttribArray = (PFNGLENABLEVERTEXATTRIBARRAYPROC)load("glEnableVertexAttribArray");
  p_glDisableVertexAttribArray = (PFNGLDISABLEVERTEXATTRIBARRAYPROC)load("glDisableVertexAttribArray");
  p_glVertexAttribPointer = (PFNGLVERTEXATTRIBPOINTERPROC)load("glVertexAttribPointer");
  p_glActiveTexture = (PFNGLACTIVETEXTUREPROC)load("glActiveTexture");

  p_glGenFramebuffers = (PFNGLGENFRAMEBUFFERSPROC)load("glGenFramebuffers");
  if (!p_glGenFramebuffers)
    p_glGenFramebuffers = (PFNGLGENFRAMEBUFFERSPROC)load("glGenFramebuffersEXT");

  p_glBindFramebuffer = (PFNGLBINDFRAMEBUFFERPROC)load("glBindFramebuffer");
  if (!p_glBindFramebuffer)
    p_glBindFramebuffer = (PFNGLBINDFRAMEBUFFERPROC)load("glBindFramebufferEXT");

  p_glFramebufferTexture2D = (PFNGLFRAMEBUFFERTEXTURE2DPROC)load("glFramebufferTexture2D");
  if (!p_glFramebufferTexture2D)
    p_glFramebufferTexture2D = (PFNGLFRAMEBUFFERTEXTURE2DPROC)load("glFramebufferTexture2DEXT");

  p_glCheckFramebufferStatus = (PFNGLCHECKFRAMEBUFFERSTATUSPROC)load("glCheckFramebufferStatus");
  if (!p_glCheckFramebufferStatus)
    p_glCheckFramebufferStatus = (PFNGLCHECKFRAMEBUFFERSTATUSPROC)load("glCheckFramebufferStatusEXT");

  p_glDeleteFramebuffers = (PFNGLDELETEFRAMEBUFFERSPROC)load("glDeleteFramebuffers");
  if (!p_glDeleteFramebuffers)
    p_glDeleteFramebuffers = (PFNGLDELETEFRAMEBUFFERSPROC)load("glDeleteFramebuffersEXT");

  if (!p_glCreateShader || !p_glShaderSource || !p_glCompileShader ||
      !p_glCreateProgram || !p_glLinkProgram || !p_glUseProgram ||
      !p_glActiveTexture || !p_glGenFramebuffers || !p_glBindFramebuffer) {
    printf("OpenGL 2.0 / FBO functions not available on this Windows driver.\n");
    return false;
  }

  gl_funcs_loaded = true;
  return true;
}

#define glCreateShader p_glCreateShader
#define glShaderSource p_glShaderSource
#define glCompileShader p_glCompileShader
#define glGetShaderiv p_glGetShaderiv
#define glGetShaderInfoLog p_glGetShaderInfoLog
#define glDeleteShader p_glDeleteShader
#define glCreateProgram p_glCreateProgram
#define glAttachShader p_glAttachShader
#define glBindAttribLocation p_glBindAttribLocation
#define glLinkProgram p_glLinkProgram
#define glGetProgramiv p_glGetProgramiv
#define glGetProgramInfoLog p_glGetProgramInfoLog
#define glDeleteProgram p_glDeleteProgram
#define glGetUniformLocation p_glGetUniformLocation
#define glUseProgram p_glUseProgram
#define glUniform1f p_glUniform1f
#define glUniform1i p_glUniform1i
#define glUniform2f p_glUniform2f
#define glUniformMatrix4fv p_glUniformMatrix4fv
#define glEnableVertexAttribArray p_glEnableVertexAttribArray
#define glDisableVertexAttribArray p_glDisableVertexAttribArray
#define glVertexAttribPointer p_glVertexAttribPointer
#define glActiveTexture p_glActiveTexture
#define glGenFramebuffers p_glGenFramebuffers
#define glBindFramebuffer p_glBindFramebuffer
#define glFramebufferTexture2D p_glFramebufferTexture2D
#define glCheckFramebufferStatus p_glCheckFramebufferStatus
#define glDeleteFramebuffers p_glDeleteFramebuffers
#endif

struct ShaderParam {
  std::string name;
  std::string desc;
  float value;
  float min;
  float max;
  float step;
  float default_value;
};

struct ShaderPass {
  GLuint program;
  GLuint fbo;
  GLuint texture;
  GLint loc_MVPMatrix;
  GLint loc_FrameDirection;
  GLint loc_FrameCount;
  GLint loc_OutputSize;
  GLint loc_TextureSize;
  GLint loc_InputSize;
  GLint loc_Texture;
  std::vector<ShaderParam> params;

  ShaderPass()
      : program(0), fbo(0), texture(0), loc_MVPMatrix(-1),
        loc_FrameDirection(-1), loc_FrameCount(-1), loc_OutputSize(-1),
        loc_TextureSize(-1), loc_InputSize(-1), loc_Texture(-1) {}
};

static std::vector<ShaderPass> passes;
static std::vector<std::pair<std::string, float>> user_params;
static bool shader_enabled = false;
static int frame_count = 0;
static int current_fbo_width = 0;
static int current_fbo_height = 0;

static void trim_ws(std::string &s) {
  while (!s.empty() && (s.front() == ' ' || s.front() == '\t' || s.front() == '\r' || s.front() == '\n'))
    s.erase(0, 1);
  while (!s.empty() && (s.back() == ' ' || s.back() == '\t' || s.back() == '\r' || s.back() == '\n'))
    s.pop_back();
}

static void parse_user_params() {
  user_params.clear();
  const char *params_str = PrefsFindString("shader_params");
  if (!params_str || !*params_str)
    return;

  std::stringstream ss(params_str);
  std::string pair;
  while (std::getline(ss, pair, ',')) {
    size_t eq = pair.find('=');
    if (eq != std::string::npos) {
      std::string key = pair.substr(0, eq);
      trim_ws(key);
      try {
        float val = std::stof(pair.substr(eq + 1));
        user_params.push_back({key, val});
      } catch (...) {
      }
    }
  }
}

static std::string load_file(const char *path) {
  if (!path)
    return "";
  std::ifstream f(path);
  if (!f.is_open())
    return "";
  std::stringstream buffer;
  buffer << f.rdbuf();
  return buffer.str();
}

static GLuint compile_shader(GLenum type, const std::string &source) {
  GLuint shader = glCreateShader(type);
  if (!shader)
    return 0;

  std::string preamble = "#version 120\n#define PARAMETER_UNIFORM\n";
  if (type == GL_VERTEX_SHADER) {
    preamble += "#define VERTEX\n";
  } else {
    preamble += "#define FRAGMENT\n";
  }

  std::stringstream ss(source);
  std::string line;
  std::string filtered_source;
  while (std::getline(ss, line)) {
    if (line.find("#pragma parameter") == 0)
      continue;
    filtered_source += line + "\n";
  }

  const char *sources[2] = {preamble.c_str(), filtered_source.c_str()};
  glShaderSource(shader, 2, sources, NULL);
  glCompileShader(shader);

  GLint status = GL_FALSE;
  glGetShaderiv(shader, GL_COMPILE_STATUS, &status);
  if (status == GL_FALSE) {
    char buffer[4096];
    glGetShaderInfoLog(shader, sizeof(buffer), NULL, buffer);
    printf("Shader compile error (%s):\n%s\n",
           (type == GL_VERTEX_SHADER ? "VERTEX" : "FRAGMENT"), buffer);
    glDeleteShader(shader);
    return 0;
  }
  return shader;
}

static void free_passes() {
  for (size_t i = 0; i < passes.size(); ++i) {
    if (passes[i].program)
      glDeleteProgram(passes[i].program);
    if (passes[i].fbo)
      glDeleteFramebuffers(1, &passes[i].fbo);
    if (passes[i].texture)
      glDeleteTextures(1, &passes[i].texture);
  }
  passes.clear();
  shader_enabled = false;
  current_fbo_width = 0;
  current_fbo_height = 0;
}

static void check_fbos(int width, int height) {
  if (width == current_fbo_width && height == current_fbo_height)
    return;

  for (size_t i = 0; i < passes.size(); ++i) {
    if (i == passes.size() - 1)
      continue;

    if (passes[i].fbo == 0) {
      glGenFramebuffers(1, &passes[i].fbo);
      glGenTextures(1, &passes[i].texture);
    }

    glBindTexture(GL_TEXTURE_2D, passes[i].texture);
    glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, width, height, 0, GL_RGBA,
                 GL_UNSIGNED_BYTE, NULL);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);

    glBindFramebuffer(GL_FRAMEBUFFER, passes[i].fbo);
    glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D,
                           passes[i].texture, 0);

    GLenum status = glCheckFramebufferStatus(GL_FRAMEBUFFER);
    if (status != GL_FRAMEBUFFER_COMPLETE) {
      printf("FBO Error for pass %zu: %x\n", i, status);
    }
  }
  glBindFramebuffer(GL_FRAMEBUFFER, 0);
  current_fbo_width = width;
  current_fbo_height = height;
}

bool video_shader_init(void) {
#if defined(_WIN32) || defined(__APPLE__)
  if (!load_gl_functions())
    return false;
#endif

  std::vector<std::string> shader_paths;
  const char *shader_path_str;
  int idx = 0;

  while ((shader_path_str = PrefsFindString("shader", idx++))) {
    if (!shader_path_str || !*shader_path_str)
      continue;

    std::stringstream ss(shader_path_str);
    std::string segment;
    while (std::getline(ss, segment, ',')) {
      trim_ws(segment);
      if (!segment.empty())
        shader_paths.push_back(segment);
    }
  }

  if (shader_paths.empty()) {
    free_passes();
    return false;
  }

  parse_user_params();
  free_passes();

  printf("Initializing %zu shader(s)\n", shader_paths.size());

  for (const auto &path : shader_paths) {
    std::string shader_source = load_file(path.c_str());
    if (shader_source.empty()) {
      printf("Failed to load shader file: %s\n", path.c_str());
      free_passes();
      return false;
    }

    GLuint vert = compile_shader(GL_VERTEX_SHADER, shader_source);
    if (!vert) {
      free_passes();
      return false;
    }

    GLuint frag = compile_shader(GL_FRAGMENT_SHADER, shader_source);
    if (!frag) {
      glDeleteShader(vert);
      free_passes();
      return false;
    }

    GLuint prog = glCreateProgram();
    glAttachShader(prog, vert);
    glAttachShader(prog, frag);

    glBindAttribLocation(prog, 0, "VertexCoord");
    glBindAttribLocation(prog, 1, "TexCoord");
    glBindAttribLocation(prog, 2, "COLOR");

    glLinkProgram(prog);

    GLint status = GL_FALSE;
    glGetProgramiv(prog, GL_LINK_STATUS, &status);
    if (status == GL_FALSE) {
      char buffer[4096];
      glGetProgramInfoLog(prog, sizeof(buffer), NULL, buffer);
      printf("Shader link error for %s:\n%s\n", path.c_str(), buffer);
      glDeleteProgram(prog);
      glDeleteShader(vert);
      glDeleteShader(frag);
      free_passes();
      return false;
    }

    glDeleteShader(vert);
    glDeleteShader(frag);

    ShaderPass pass;
    pass.program = prog;
    pass.loc_MVPMatrix = glGetUniformLocation(prog, "MVPMatrix");
    pass.loc_FrameDirection = glGetUniformLocation(prog, "FrameDirection");
    pass.loc_FrameCount = glGetUniformLocation(prog, "FrameCount");
    pass.loc_OutputSize = glGetUniformLocation(prog, "OutputSize");
    pass.loc_TextureSize = glGetUniformLocation(prog, "TextureSize");
    pass.loc_InputSize = glGetUniformLocation(prog, "InputSize");
    pass.loc_Texture = glGetUniformLocation(prog, "Texture");

    std::stringstream stream(shader_source);
    std::string line;
    while (std::getline(stream, line)) {
      if (line.find("#pragma parameter") != std::string::npos) {
        std::stringstream iss(line);
        std::string pragma, parameter, name;
        float def, minv, maxv, step;
        iss >> pragma >> parameter >> name;

        size_t first_quote = line.find('\"');
        size_t last_quote = line.rfind('\"');
        if (first_quote != std::string::npos &&
            last_quote != std::string::npos && last_quote > first_quote) {
          std::string desc_quoted =
              line.substr(first_quote + 1, last_quote - first_quote - 1);
          std::string rest = line.substr(last_quote + 1);
          std::stringstream rest_iss(rest);
          if (rest_iss >> def >> minv >> maxv >> step) {
            ShaderParam param;
            param.name = name;
            param.desc = desc_quoted;
            param.default_value = def;
            param.value = def;
            param.min = minv;
            param.max = maxv;
            param.step = step;

            for (const auto &p : user_params) {
              if (p.first == name) {
                param.value = p.second;
                break;
              }
            }
            pass.params.push_back(param);
          }
        }
      }
    }

    passes.push_back(pass);
  }

  shader_enabled = true;
  printf("Shader(s) compiled and linked successfully. Total passes: %zu\n",
         passes.size());
  return true;
}

void video_shader_render(SDL_Texture *texture, int valid_width,
                         int valid_height, SDL_Window *window) {
  (void)valid_width;
  (void)valid_height;
  if (!shader_enabled || passes.empty())
    return;

  int tex_w = 0, tex_h = 0;
  if (SDL_QueryTexture(texture, NULL, NULL, &tex_w, &tex_h) < 0) {
    printf("Failed to query texture: %s\n", SDL_GetError());
    return;
  }

  int win_w = 0, win_h = 0;
  SDL_GL_GetDrawableSize(window, &win_w, &win_h);
  if (win_w <= 0 || win_h <= 0) {
    SDL_GetWindowSize(window, &win_w, &win_h);
  }

  if (passes.size() > 1) {
    check_fbos(win_w, win_h);
  }

  glEnableVertexAttribArray(0);
  glEnableVertexAttribArray(1);
  float pos[] = {-1.0f, -1.0f, 1.0f, -1.0f, -1.0f, 1.0f, 1.0f, 1.0f};
  float tex_coords_sdl[] = {0.0f, 1.0f, 1.0f, 1.0f, 0.0f, 0.0f, 1.0f, 0.0f};
  float tex_coords_fbo[] = {0.0f, 0.0f, 1.0f, 0.0f, 0.0f, 1.0f, 1.0f, 1.0f};

  glVertexAttribPointer(0, 2, GL_FLOAT, GL_FALSE, 0, pos);
  glVertexAttribPointer(1, 2, GL_FLOAT, GL_FALSE, 0, tex_coords_sdl);

  float mvp[16] = {1.0f, 0.0f, 0.0f, 0.0f, 0.0f, 1.0f, 0.0f, 0.0f,
                   0.0f, 0.0f, 1.0f, 0.0f, 0.0f, 0.0f, 0.0f, 1.0f};

  for (size_t i = 0; i < passes.size(); ++i) {
    ShaderPass &pass = passes[i];
    glVertexAttribPointer(1, 2, GL_FLOAT, GL_FALSE, 0,
                          (i == 0) ? tex_coords_sdl : tex_coords_fbo);

    bool last_pass = (i == passes.size() - 1);
    if (last_pass) {
      glBindFramebuffer(GL_FRAMEBUFFER, 0);
      glViewport(0, 0, win_w, win_h);
      glClearColor(0.0f, 0.0f, 0.0f, 1.0f);
      glClear(GL_COLOR_BUFFER_BIT);
    } else {
      glBindFramebuffer(GL_FRAMEBUFFER, pass.fbo);
      glViewport(0, 0, win_w, win_h);
    }

    glUseProgram(pass.program);

    for (const auto &param : pass.params) {
      GLint loc = glGetUniformLocation(pass.program, param.name.c_str());
      if (loc >= 0) {
        glUniform1f(loc, param.value);
      }
    }

    glActiveTexture(GL_TEXTURE0);
    if (i == 0) {
      float tex_w_fl = 1.0f, tex_h_fl = 1.0f;
      SDL_GL_BindTexture(texture, &tex_w_fl, &tex_h_fl);
    } else {
      glBindTexture(GL_TEXTURE_2D, passes[i - 1].texture);
    }

    if (pass.loc_Texture != -1)
      glUniform1i(pass.loc_Texture, 0);
    if (pass.loc_MVPMatrix != -1)
      glUniformMatrix4fv(pass.loc_MVPMatrix, 1, GL_FALSE, mvp);
    if (pass.loc_FrameCount != -1)
      glUniform1i(pass.loc_FrameCount, frame_count);
    if (pass.loc_FrameDirection != -1)
      glUniform1i(pass.loc_FrameDirection, 1);
    if (pass.loc_OutputSize != -1)
      glUniform2f(pass.loc_OutputSize, (float)win_w, (float)win_h);

    float input_w = (i == 0) ? (float)tex_w : (float)win_w;
    float input_h = (i == 0) ? (float)tex_h : (float)win_h;
    if (pass.loc_TextureSize != -1)
      glUniform2f(pass.loc_TextureSize, input_w, input_h);
    if (pass.loc_InputSize != -1)
      glUniform2f(pass.loc_InputSize, input_w, input_h);

    glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);

    if (i == 0) {
      SDL_GL_UnbindTexture(texture);
    }
  }

  frame_count++;

  glDisableVertexAttribArray(0);
  glDisableVertexAttribArray(1);
  glUseProgram(0);
  glBindFramebuffer(GL_FRAMEBUFFER, 0);
}

bool video_shader_is_enabled(void) { return shader_enabled; }

void video_shader_reload(void) {
  if (!video_shader_is_enabled())
    return;
  printf("Reloading shaders...\n");
  video_shader_init();
}
