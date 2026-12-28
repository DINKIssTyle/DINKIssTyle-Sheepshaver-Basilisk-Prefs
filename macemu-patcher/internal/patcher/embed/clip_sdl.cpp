/*
 *  clip_sdl.cpp - Cross-platform SDL2 Clipboard with multi-language encoding
 *  (BasiliskII bidirectional: Mac <-> Host)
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
#include "cpu_emulation.h"
#include "emul_op.h"
#include "macos_util.h"
#include "main.h"
#include "prefs.h"

#define DEBUG 0
#include "debug.h"

static bool no_clip_conversion = false;
static bool we_put_this_data = false;
static int name_encoding = 0;

#ifdef _WIN32
static UINT get_mac_codepage(int enc) {
  switch (enc) {
  case 1:  return 932;   // Japanese (Shift-JIS)
  case 2:  return 950;   // Chinese Traditional (Big5)
  case 3:  return 949;   // Korean (Unified Hangul / EUC-KR superset)
  case 4:  return 28596; // Arabic (ISO-8859-6)
  case 5:  return 28598; // Hebrew (ISO-8859-8)
  case 6:  return 28597; // Greek (ISO-8859-7)
  case 7:  return 20866; // Cyrillic (KOI8-R)
  case 25: return 936;   // Chinese Simplified (GBK / GB2312)
  default: return 10000; // Mac Roman
  }
}

static char *convert_codepage(const char *input, size_t input_len,
                              UINT from_cp, UINT to_cp, size_t *output_len) {
  int wlen = MultiByteToWideChar(from_cp, 0, input, (int)input_len, NULL, 0);
  if (wlen <= 0)
    return NULL;
  wchar_t *wbuf = (wchar_t *)malloc((size_t)wlen * sizeof(wchar_t));
  if (!wbuf)
    return NULL;
  MultiByteToWideChar(from_cp, 0, input, (int)input_len, wbuf, wlen);

  int olen = WideCharToMultiByte(to_cp, 0, wbuf, wlen, NULL, 0, NULL, NULL);
  if (olen <= 0) {
    free(wbuf);
    return NULL;
  }
  char *out = (char *)malloc((size_t)olen + 1);
  if (!out) {
    free(wbuf);
    return NULL;
  }
  WideCharToMultiByte(to_cp, 0, wbuf, wlen, out, olen, NULL, NULL);
  out[olen] = '\0';
  *output_len = (size_t)olen;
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

static char *convert_encoding(const char *input, size_t input_len,
                              const char *from_enc, const char *to_enc,
                              size_t *output_len) {
  iconv_t cd = iconv_open(to_enc, from_enc);
  if (cd == (iconv_t)-1)
    return NULL;

  size_t out_size = input_len * 4 + 1;
  char *output = (char *)malloc(out_size);
  if (!output) {
    iconv_close(cd);
    return NULL;
  }

  char *in_ptr = (char *)input;
  char *out_ptr = output;
  size_t in_left = input_len;
  size_t out_left = out_size - 1;

  size_t result = iconv(cd, &in_ptr, &in_left, &out_ptr, &out_left);
  if (result == (size_t)-1) {
    free(output);
    iconv_close(cd);
    return NULL;
  }

  *out_ptr = '\0';
  *output_len = (size_t)(out_ptr - output);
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
  D(bug("GetScrap handle %p, type %08x, offset %d\n", handle, type, offset));

  if (type != FOURCC('T', 'E', 'X', 'T'))
    return;

  if (!SDL_HasClipboardText())
    return;

  char *text = SDL_GetClipboardText();
  if (!text || strlen(text) == 0) {
    if (text)
      SDL_free(text);
    return;
  }

  size_t len = strlen(text);
  char *mac_text = NULL;
  size_t mac_len = 0;

  if (!no_clip_conversion && name_encoding != 0) {
#ifdef _WIN32
    mac_text = convert_codepage(text, len, CP_UTF8, get_mac_codepage(name_encoding), &mac_len);
#else
    mac_text = convert_encoding(text, len, "UTF-8", get_mac_encoding(name_encoding), &mac_len);
#endif
  }

  if (!mac_text) {
    mac_text = (char *)malloc(len + 1);
    if (!mac_text) {
      SDL_free(text);
      return;
    }
    memcpy(mac_text, text, len);
    mac_text[len] = '\0';
    mac_len = len;
  }
  SDL_free(text);

  for (size_t i = 0; i < mac_len; i++) {
    if (mac_text[i] == '\n')
      mac_text[i] = '\r';
  }

  M68kRegisters r;
  r.d[0] = (uint32)mac_len;
  Execute68kTrap(0xa71e, &r);
  uint32 scrap_area = r.a[0];

  if (scrap_area == 0) {
    free(mac_text);
    return;
  }

  Host2Mac_memcpy(scrap_area, mac_text, (uint32)mac_len);

  static uint8 proc[] = {
      0x59, 0x8f,
      0xa9, 0xfc,
      0x2f, 0x3c, 0, 0, 0, 0,
      0x2f, 0x3c, 'T', 'E', 'X', 'T',
      0x2f, 0x3c, 0, 0, 0, 0,
      0xa9, 0xfe,
      0x58, 0x8f,
      M68K_RTS >> 8, M68K_RTS & 0xff
  };

  r.d[0] = sizeof(proc);
  Execute68kTrap(0xa71e, &r);
  uint32 proc_area = r.a[0];

  if (proc_area) {
    Host2Mac_memcpy(proc_area, proc, sizeof(proc));
    WriteMacInt32(proc_area + 6, (uint32)mac_len);
    WriteMacInt32(proc_area + 18, scrap_area);
    we_put_this_data = true;
    Execute68k(proc_area, &r);

    r.a[0] = proc_area;
    Execute68kTrap(0xa01f, &r);
  }

  r.a[0] = scrap_area;
  Execute68kTrap(0xa01f, &r);
  free(mac_text);
}

void PutScrap(uint32 type, void *scrap, int32 length) {
  D(bug("PutScrap type %08x, data %p, length %d\n", type, scrap, length));

  if (we_put_this_data) {
    we_put_this_data = false;
    return;
  }

  if (type != FOURCC('T', 'E', 'X', 'T'))
    return;

  if (length <= 0 || scrap == NULL)
    return;

  char *temp = (char *)malloc((size_t)length + 1);
  if (!temp)
    return;

  const uint8 *src = (const uint8 *)scrap;
  for (int32 i = 0; i < length; i++) {
    uint8 c = src[i];
    if (c == '\r')
      c = '\n';
    temp[i] = (char)c;
  }
  temp[length] = '\0';

  char *utf8_text = NULL;
  size_t utf8_len = 0;

  if (!no_clip_conversion && name_encoding != 0) {
#ifdef _WIN32
    utf8_text = convert_codepage(temp, (size_t)length, get_mac_codepage(name_encoding), CP_UTF8, &utf8_len);
#else
    utf8_text = convert_encoding(temp, (size_t)length, get_mac_encoding(name_encoding), "UTF-8", &utf8_len);
#endif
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
void ZeroScrap() { we_put_this_data = false; }
