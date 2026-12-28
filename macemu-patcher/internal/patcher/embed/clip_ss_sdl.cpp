/*
 *  clip_ss_sdl.cpp - SDL2 Mac -> Host Clipboard with multi-language encoding
 *  (SheepShaver Linux/Windows - safe unidirectional without guest extension)
 *
 *  Copyright (C) 2026 DINKIssTyle
 *
 *  This program is free software; you can redistribute it and/or modify
 *  it under the terms of the GNU General Public License as published by
 *  the Free Software Foundation; either version 2 of the License, or
 *  (at your option) any later version.
 */

#include "sysdeps.h"

#include <SDL.h>
#include <cstdlib>
#include <cstring>

#ifdef _WIN32
#include <windows.h>
#else
#include <errno.h>
#include <iconv.h>
#endif

#include "clip.h"
#include "prefs.h"

#define DEBUG 0
#include "debug.h"

static bool no_clip_conversion = false;
static int name_encoding = 0;

#ifdef _WIN32
static UINT get_mac_codepage(int enc) {
  switch (enc) {
  case 1:  return 932;
  case 2:  return 950;
  case 3:  return 949;
  case 4:  return 28596;
  case 5:  return 28598;
  case 6:  return 28597;
  case 7:  return 20866;
  case 25: return 936;
  default: return 10000;
  }
}

static char *convert_to_utf8(const char *input, size_t input_len, int enc) {
  UINT from_cp = get_mac_codepage(enc);
  int wlen = MultiByteToWideChar(from_cp, 0, input, (int)input_len, NULL, 0);
  if (wlen <= 0) return NULL;
  wchar_t *wbuf = (wchar_t *)malloc((size_t)wlen * sizeof(wchar_t));
  if (!wbuf) return NULL;
  MultiByteToWideChar(from_cp, 0, input, (int)input_len, wbuf, wlen);
  int olen = WideCharToMultiByte(CP_UTF8, 0, wbuf, wlen, NULL, 0, NULL, NULL);
  if (olen <= 0) { free(wbuf); return NULL; }
  char *out = (char *)malloc((size_t)olen + 1);
  if (!out) { free(wbuf); return NULL; }
  WideCharToMultiByte(CP_UTF8, 0, wbuf, wlen, out, olen, NULL, NULL);
  out[olen] = '\0';
  free(wbuf);
  return out;
}
#else
static const char *get_mac_encoding(int enc) {
  switch (enc) {
  case 1:  return "EUC-JP";
  case 2:  return "BIG5";
  case 3:  return "EUC-KR";
  case 4:  return "ISO-8859-6";
  case 5:  return "ISO-8859-8";
  case 6:  return "ISO-8859-7";
  case 7:  return "KOI8-R";
  case 25: return "GB2312";
  default: return "MACINTOSH";
  }
}

static char *convert_to_utf8(const char *input, size_t input_len, int enc) {
  iconv_t cd = iconv_open("UTF-8", get_mac_encoding(enc));
  if (cd == (iconv_t)-1) return NULL;
  size_t out_size = input_len * 4 + 1;
  char *output = (char *)malloc(out_size);
  if (!output) { iconv_close(cd); return NULL; }
  char *in_ptr = (char *)input;
  char *out_ptr = output;
  size_t in_left = input_len;
  size_t out_left = out_size - 1;
  if (iconv(cd, &in_ptr, &in_left, &out_ptr, &out_left) == (size_t)-1) {
    free(output);
    iconv_close(cd);
    return NULL;
  }
  *out_ptr = '\0';
  iconv_close(cd);
  return output;
}
#endif

void ClipInit(void) {
  no_clip_conversion = PrefsFindBool("noclipconversion");
  name_encoding = PrefsFindInt32("name_encoding");
}

void ClipExit(void) {}

void GetScrap(void **handle, uint32 type, int32 offset) {
  (void)handle;
  (void)type;
  (void)offset;
}

void PutScrap(uint32 type, void *scrap, int32 length) {
  D(bug("PutScrap type %08x, data %p, length %d\n", type, scrap, length));
  if (type != FOURCC('T', 'E', 'X', 'T') || length <= 0 || scrap == NULL)
    return;

  char *temp = (char *)malloc((size_t)length + 1);
  if (!temp)
    return;

  const uint8 *src = (const uint8 *)scrap;
  for (int32 i = 0; i < length; i++) {
    uint8 c = src[i];
    if (c == '\r') c = '\n';
    temp[i] = (char)c;
  }
  temp[length] = '\0';

  char *utf8_text = NULL;
  if (!no_clip_conversion && name_encoding != 0) {
    utf8_text = convert_to_utf8(temp, (size_t)length, name_encoding);
  }

  if (utf8_text) {
    SDL_SetClipboardText(utf8_text);
    free(utf8_text);
  } else {
    SDL_SetClipboardText(temp);
  }

  free(temp);
}

void ClipboardSelectionClear(void *xev) { (void)xev; }
void ClipboardSelectionRequest(void *req) { (void)req; }
void ZeroScrap() {}
