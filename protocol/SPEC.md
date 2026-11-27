# Рядом — wire protocol v1

Frozen contract between the Go host and the Android client.
Integers are little-endian. Do not add fields or change type ids.

The video payload is H.264 Annex B (one access unit per message).
There is no JPEG mode.

## Transport

- Control TCP: host binds `0.0.0.0`, default port 49500.
  If 49500 or 49501 is taken, try 49502/49503, then 49504/49505, and so on.
- Video TCP: `control_port + 1`.
- `TCP_NODELAY` on every socket.
- One client at a time. A second control connection is closed.
- mDNS service type `_ryadom._tcp`, port = control port, TXT `vn=1`.

## Framing

Both sockets use the same frame:

```
u32 payload_len     // bytes after this field
u8  type
u8  body[payload_len-1]
```

`payload_len` includes the type byte. Valid range: 1 .. 8388608.
A reader that sees 0 or a larger value closes the socket.

## Control messages

| id | name | direction | body |
|----|------|-----------|------|
| 1 | ClientHello | C→H | `u8 version`, `u16 name_len`, `u8 name[name_len]` |
| 2 | ServerHello | H→C | `u8 version`, `u16 screen_w`, `u16 screen_h`, `u16 video_port` |
| 3 | Auth | C→H | `u8 pin[6]` ASCII digits |
| 4 | AuthOk | H→C | `u8 token[16]` |
| 5 | AuthFail | H→C | `u8 attempts_left` |
| 6 | Ping | C→H | `u64 client_unix_nano` |
| 7 | Pong | H→C | `u64 client_unix_nano`, `u64 host_unix_nano` |
| 8 | Pointer | C→H | `u16 x`, `u16 y`, `u8 buttons`, `i16 wheel` |
| 9 | Key | C→H | `u16 hid`, `u8 action`, `u8 mods` |
| 10 | Text | C→H | `u32 n`, `u8 utf8[n]` (`n` ≤ 4096) |
| 11 | Bye | both | empty |
| 12 | RequestKeyframe | C→H | empty |
| 13 | Quality | C→H | `u8 mode`, optionally `u8 fps`, `u16 max_w` |
| 14 | Geometry | H→C | `u16 width`, `u16 height` |
| 15 | Displays | H→C | `u8 current`, `u8 count`, then `count` monitors: `u8 index`, `i32 x`, `i32 y`, `u16 w`, `u16 h` |
| 16 | SelectDisplay | C→H | `u8 index` |
| 18 | PairGrant | H→C | `u16 name_len`, name, `u8 host_id[16]`, `u8 key[32]` |
| 19 | PairAuth | C→H | `u8 host_id[16]`, `u8 key[32]` |

`version` is 1. Any other version closes the socket.

`name_len` ≤ 64. Name is UTF-8.

`screen_w` / `screen_h` are the full desktop size in pixels.
`Geometry` is the encoded picture size (even width and height).
Normalized pointer coordinates refer to the encoded picture, which is a
uniform scale of the full desktop:

```
px = x * (screen_w - 1) / 65535
py = y * (screen_h - 1) / 65535
```

When `screen_w` is 1, `px` is 0 (same for height).

`buttons`: bit0 left, bit1 right, bit2 middle. 1 means down.
`wheel`: positive is scroll up, negative is scroll down. Zero if none.

`action`: 1 down, 0 up.
`mods`: bit0 ctrl, bit1 alt, bit2 shift, bit3 meta (Win).
`hid` value 0 means the message only updates modifiers and carries no key.

`Quality` is one byte for an old preset, or four bytes when width and frame
rate are chosen separately. `mode`: 0 eco (15 fps, max width 960), 1 normal
(24 fps, max width 1280), 2 fast (45 fps, max width 960). If `fps` is 5..60
and `max_w` is 640..1920, those values replace the preset. Default is normal.
Host answers a size change with `Geometry` and then an IDR frame.

### Control order

1. Client sends `ClientHello`.
2. Host sends `ServerHello`.
3. Client sends `Auth` until `AuthOk` or the socket closes.
4. After `AuthOk` the client may send Ping, Pointer, Key, Text, Quality,
   RequestKeyframe, Bye. The host may send Pong, Geometry, Bye.

PIN: six digits, leading zeros allowed, new value on each host start.
Compare in constant time. Five bad attempts lock auth for 30 seconds.
During the lock `AuthFail.attempts_left` is 0.

The 16-byte token is random and is valid only for the video socket of this
session. The client opens video only after `AuthOk`.

## Video messages

| id | name | direction | body |
|----|------|-----------|------|
| 20 | VideoHello | C→H | `u8 token[16]` |
| 21 | Frame | H→C | `u32 seq`, `u64 capture_unix_nano`, `u8 flags`, Annex B bytes |

`VideoHello` is the first message on the video socket and must arrive within
5 seconds. A token mismatch closes the socket.
After that the host sends `Frame` and, when system playback can be captured, `Audio`.
`seq` on a frame starts at 1 and increases by 1. Audio has its own sequence.

`flags` bit0 = IDR. Other bits stay 0.
Each `Frame` body tail is exactly one H.264 access unit in Annex B
(4-byte start codes `00 00 00 01`).
An IDR access unit contains SPS (NAL type 7), PPS (NAL type 8) and an IDR
slice (NAL type 5). Non-IDR access units contain a coded slice (NAL type 1).
Profile is Baseline, no B-frames. The decoder must be able to show a frame
as soon as that access unit arrives.

The host does not send a frame when the desktop image is unchanged.
The client keeps showing the last decoded frame.

## Audio

| id | name | direction | body |
|----|------|-----------|------|
| 22 | Audio | H→C | `u32 seq`, `u32 rate`, `u8 channels`, `u8 codec`, `u8 payload[]` |

`rate` is 48000 and `channels` is 2. `codec` is 0 for PCM s16le interleaved (same as the old pad byte) or 1 for one Opus packet. The rest of the body is the payload: 3840 bytes of PCM (20 ms, 960 frames) or exactly one Opus packet (not an Ogg page).
The host encodes with libopus via ffmpeg when that encoder exists (48 kHz stereo, 20 ms, about 48 kbit/s, low-delay). If ffmpeg has no libopus/opus, it sends codec 0 PCM.
The host sends `Audio` on the control connection, so a large video frame cannot hold it back. A client also accepts `Audio` on the video connection.
The client may ignore `Audio`. A client that plays it drops a packet when playback falls behind.

## Log

| id | name | direction | body |
|----|------|-----------|------|
| 23 | Log | H→C | `u16 n`, `u8 utf8[n]`, `n` ≤ 1024 |

One text line about the host session. The client may ignore it.
Existing ClientHello, Auth, Pointer and Frame bytes stay unchanged.

## Host keyboard

| id | name | direction | body |
|----|------|-----------|------|
| 24 | HostKeyboard | C→H | `u8 show` |

`show` 0 hides the computer's on-screen keyboard, 1 shows it.
Typing stays on the client unless the user turns this on.

## HID usage ids

Keyboard usages (USB HID), not Android keycodes and not X11 keysyms.

| key | id | key | id |
|-----|----|-----|----|
| a/A | 0x04 | b/B | 0x05 |
| c | 0x06 | d | 0x07 |
| e | 0x08 | f | 0x09 |
| g | 0x0A | h | 0x0B |
| i | 0x0C | j | 0x0D |
| k | 0x0E | l | 0x0F |
| m | 0x10 | n | 0x11 |
| o | 0x12 | p | 0x13 |
| q | 0x14 | r | 0x15 |
| s | 0x16 | t | 0x17 |
| u | 0x18 | v | 0x19 |
| w | 0x1A | x | 0x1B |
| y | 0x1C | z | 0x1D |
| 1 | 0x1E | 2 | 0x1F |
| 3 | 0x20 | 4 | 0x21 |
| 5 | 0x22 | 6 | 0x23 |
| 7 | 0x24 | 8 | 0x25 |
| 9 | 0x26 | 0 | 0x27 |
| Enter | 0x28 | Escape | 0x29 |
| Backspace | 0x2A | Tab | 0x2B |
| Space | 0x2C | F1 | 0x3A |
| F2 | 0x3B | F3 | 0x3C |
| F4 | 0x3D | F5 | 0x3E |
| F6 | 0x3F | F7 | 0x40 |
| F8 | 0x41 | F9 | 0x42 |
| F10 | 0x43 | F11 | 0x44 |
| F12 | 0x45 | Right | 0x4F |
| Left | 0x50 | Down | 0x51 |
| Up | 0x52 | | |

Letters and digits above are the HID ids for those keys. Cyrillic and any
other text travel in `Text`, not in `Key`.

If ctrl, alt, or meta is active and the user commits one ASCII letter or
digit, the client sends `Key` (down and up) with that HID id and the mods
byte, not `Text`.

## Test vectors

Bytes are the whole frame, including `payload_len`.

ClientHello version 1, name `phone`:

```
09 00 00 00 01 01 05 00 70 68 6f 6e 65
```

Auth PIN `042069`:

```
07 00 00 00 03 30 34 32 30 36 39
```

Pointer x=0, y=65535, left down, wheel 0:

```
08 00 00 00 08 00 00 ff ff 01 00 00
```

Frame seq=1, timestamp 0, IDR flag, empty Annex B (legal only in this vector):

```
0e 00 00 00 15 01 00 00 00 00 00 00 00 00 00 00 00 01
```

`0x15` is type 21. `payload_len` is 14.
