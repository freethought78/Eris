// Package avenc, on Windows: captures the screen with FFmpeg's ddagrab
// (Windows' desktop duplication) and encodes it with the first H.264
// encoder this PC has: NVENC (NVIDIA), AMF (AMD), QSV (Intel), or Windows'
// own Media Foundation encoder. Same interface as on Linux.
//
// Base level: frames come from the graphics card to memory (hwdownload)
// and are scaled there for the quality ladder; a zero-copy path (encoding
// the captured textures directly) would cost less CPU. Built and checked to
// compile; not yet tried on a real Windows PC.
package avenc

/*
#cgo pkg-config: libavfilter libavcodec libavutil
#include <stdlib.h>
#include <string.h>
#include <libavcodec/avcodec.h>
#include <libavutil/opt.h>
#include <libavfilter/avfilter.h>
#include <libavfilter/buffersink.h>

typedef struct {
	AVFilterGraph *graph;
	AVFilterContext *sink;
	AVCodecContext *enc;
	AVFrame *frame;
	AVPacket *out;
	int64_t n;
	int want_key;
	int roomy; // keys.go
} eris_enc;

static void eris_verbose(void) { av_log_set_level(AV_LOG_VERBOSE); }

// ddagrab (as a source filter) -> to memory -> scaled -> NV12 -> sink.
static int eris_open_capture(eris_enc *e, const char *desc) {
	e->graph = avfilter_graph_alloc();
	if (!e->graph) return AVERROR(ENOMEM);
	AVFilterInOut *in = avfilter_inout_alloc();
	if (!in) return AVERROR(ENOMEM);
	int err = avfilter_graph_create_filter(&e->sink, avfilter_get_by_name("buffersink"), "out", NULL, NULL, e->graph);
	if (err < 0) { avfilter_inout_free(&in); return err; }
	in->name = av_strdup("out");
	in->filter_ctx = e->sink;
	in->pad_idx = 0;
	in->next = NULL;
	AVFilterInOut *outs = NULL;
	err = avfilter_graph_parse_ptr(e->graph, desc, &in, &outs, NULL);
	avfilter_inout_free(&in);
	avfilter_inout_free(&outs);
	if (err < 0) return err;
	return avfilter_graph_config(e->graph, NULL);
}

// The encoder's buffer, in bits: how much bigger than the others one picture may be (keys.go).
static int eris_room(int64_t bps, int fps, int roomy) {
	return (int)(roomy && fps > 8 ? bps / 8 : bps / fps);
}

// How the picture is renewed (keys.go): 0 = keyframes when asked for, and bit by bit where the encoder can (AMD's and
// Intel's; NVIDIA's always does); 1 = only when asked for; 2 = a keyframe every second, too.
static int eris_open_encoder(eris_enc *e, const char *name, int w, int h, int fps, int kbps, int how) {
	// "h264_mf_sw": Windows' own H.264 encoder on the processor, the last try.
	int sw = strcmp(name, "h264_mf_sw") == 0;
	const AVCodec *codec = avcodec_find_encoder_by_name(sw ? "h264_mf" : name);
	if (!codec) return AVERROR_ENCODER_NOT_FOUND;
	AVCodecContext *c = avcodec_alloc_context3(codec);
	c->width = w;
	c->height = h;
	c->pix_fmt = AV_PIX_FMT_NV12;
	c->time_base = (AVRational){1, fps};
	c->framerate = (AVRational){fps, 1};
	c->bit_rate = (int64_t)kbps * 1000;
	c->rc_max_rate = c->bit_rate;
	c->rc_buffer_size = eris_room(c->bit_rate, fps, e->roomy);
	c->gop_size = how == 2 || strstr(name, "nvenc") ? fps : 3600 * fps; // (NVIDIA's: how long one renewal takes)
	c->max_b_frames = 0;
	c->flags |= AV_CODEC_FLAG_LOW_DELAY;
	AVDictionary *o = NULL;
	// Low delay, each encoder with its own options: several share an
	// option's name with different values ("preset", "quality"), and one
	// encoder's value made another refuse to start (Dev Notes #105: a PC
	// whose NVIDIA driver is too old for NVENC got no encoder at all).
	if (strstr(name, "nvenc")) {
		av_dict_set(&o, "preset", "p1", 0);
		av_dict_set(&o, "tune", "ull", 0);
		av_dict_set(&o, "zerolatency", "1", 0);
		av_dict_set(&o, "delay", "0", 0);
		av_dict_set(&o, "rc-lookahead", "0", 0);
		av_dict_set(&o, "intra-refresh", "1", 0);
		av_dict_set(&o, "forced-idr", "1", 0);
		av_dict_set(&o, "rc", "cbr", 0);
	} else if (strstr(name, "amf")) {
		av_dict_set(&o, "usage", "ultralowlatency", 0);
		av_dict_set(&o, "quality", "speed", 0);
		av_dict_set(&o, "rc", "cbr", 0);
		av_dict_set(&o, "forced_idr", "1", 0);
		if (how < 2) c->gop_size = 0; // none by the clock
		if (how == 0) av_dict_set_int(&o, "intra_refresh_mb", ((w + 15) / 16 * ((h + 15) / 16) + fps - 1) / fps, 0); // all in a second
	} else if (strstr(name, "qsv")) {
		av_dict_set(&o, "preset", "veryfast", 0);
		av_dict_set(&o, "async_depth", "1", 0);
		av_dict_set(&o, "look_ahead", "0", 0);
		av_dict_set(&o, "low_power", "1", 0);
		av_dict_set(&o, "forced_idr", "1", 0);
		if (how < 2) c->gop_size = 65535; // none by the clock
		if (how == 0) {
			av_dict_set(&o, "int_ref_type", "1", 0);
			av_dict_set_int(&o, "int_ref_cycle_size", fps, 0);
		}
	} else if (strstr(name, "_mf")) {
		av_dict_set(&o, "scenario", "display_remoting", 0);
		if (!sw) av_dict_set(&o, "hw_encoding", "1", 0);
		av_dict_set(&o, "rate_control", "cbr", 0);
	}
	int err = avcodec_open2(c, codec, &o);
	av_dict_free(&o);
	if (err < 0) { avcodec_free_context(&c); return err; }
	e->enc = c;
	e->out = av_packet_alloc();
	e->frame = av_frame_alloc();
	return 0;
}

static int eris_grab(eris_enc *e) {
	av_frame_unref(e->frame);
	return av_buffersink_get_frame(e->sink, e->frame);
}

static int eris_encode(eris_enc *e) {
	AVFrame *f = e->frame;
	f->pts = e->n++;
	if (e->want_key) { f->pict_type = AV_PICTURE_TYPE_I; e->want_key = 0; } else { f->pict_type = AV_PICTURE_TYPE_NONE; }
	int err = avcodec_send_frame(e->enc, f);
	if (err < 0) return err;
	av_packet_unref(e->out);
	err = avcodec_receive_packet(e->enc, e->out);
	if (err == AVERROR(EAGAIN)) return 0;
	return err < 0 ? err : 1;
}

static void eris_set_kbps(eris_enc *e, int kbps, int fps) {
	e->enc->bit_rate = (int64_t)kbps * 1000;
	e->enc->rc_max_rate = e->enc->bit_rate;
	e->enc->rc_buffer_size = eris_room(e->enc->bit_rate, fps, e->roomy);
}

static void eris_close(eris_enc *e) {
	if (e->enc) avcodec_free_context(&e->enc);
	if (e->graph) avfilter_graph_free(&e->graph);
	av_packet_free(&e->out);
	av_frame_free(&e->frame);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"log"
	"os"
	"sync/atomic"
	"time"
	"unsafe"
)

// Encoder captures and encodes one screen region.
type Encoder struct {
	e          *C.eris_enc
	fps        int
	OutW, OutH int          // the encoded picture
	Name       string       // the encoder in use
	pending    atomic.Int64 // bitrate to apply before the next frame, 0 = none
	keys       keys
}

func averr(code C.int) error {
	var buf [128]C.char
	C.av_strerror(code, &buf[0], C.size_t(len(buf)))
	return errors.New(C.GoString(&buf[0]))
}

// encoders in the order tried, when asked for "auto" or one this PC lacks.
var encoders = []string{"h264_nvenc", "h264_amf", "h264_qsv", "h264_mf", "h264_mf_sw"}

var chosen string // the one that worked, kept for the next (quality ladder) open

// Window, when set, is the one window captured (its HWND, as Electron's
// window sources give it) instead of the screen.
var Window uint64

// WindowSize: a window is fitted into a picture of the screen's shape (the
// capture keeps its first size), so its own size isn't needed here.
func WindowSize(string) (int, int, error) { return 0, 0, nil }

// Hardware says whether an encoder runs on the graphics card.
func Hardware(name string) bool {
	return name != "" && name != "libx264" && name != "h264_mf_sw"
}

// New opens capture of the main screen's region (w x h at x,y; display is
// unused on Windows) and an encoder for it, encoding at outW x outH.
// roomy: nobody plays with a controller, so keyframes get the room they need (keys.go).
func New(display string, w, h, x, y, outW, outH, fps, kbps int, encoder string, roomy bool) (*Encoder, error) {
	if outW <= 0 || outH <= 0 {
		outW, outH = w, h
	}
	if os.Getenv("ERIS_AVLOG") == "verbose" {
		C.eris_verbose()
	}
	desc := fmt.Sprintf("ddagrab=output_idx=0:framerate=%d:draw_mouse=1:offset_x=%d:offset_y=%d:video_size=%dx%d,hwdownload,format=bgra",
		fps, x, y, w, h)
	if Window != 0 {
		// One window (Windows' own window capture, FFmpeg 8's gfxcapture),
		// kept to its first size when it's resized, then fitted into the
		// picture with black bars where its shape differs.
		desc = fmt.Sprintf("gfxcapture=hwnd=%d:max_framerate=%d:capture_cursor=1:resize_mode=scale_aspect,hwdownload,format=bgra,"+
			"scale=%d:%d:force_original_aspect_ratio=decrease:flags=fast_bilinear,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
			Window, fps, outW, outH, outW, outH)
	} else if outW != w || outH != h {
		desc += fmt.Sprintf(",scale=%d:%d:flags=fast_bilinear", outW, outH)
	}
	desc += ",format=nv12"
	try := []string{}
	if chosen != "" {
		try = append(try, chosen)
	}
	if encoder != "" && encoder != "auto" {
		try = append(try, encoder)
	}
	try = append(try, encoders...)
	// Once the graphics card's encoder has worked, only it (tried again,
	// then an error): never the processor's. NVENC gets a few tries first.
	if Hardware(chosen) {
		try = []string{chosen}
	}
	var last error
	seen := map[string]int{}
	for i := 0; i < len(try); i++ {
		name := try[i]
		if seen[name] > 0 && !(seen[name] < 3 && (Hardware(chosen) || name == "h264_nvenc")) {
			continue
		}
		if seen[name] > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		seen[name]++
		e := (*C.eris_enc)(C.calloc(1, C.size_t(unsafe.Sizeof(C.eris_enc{}))))
		cdesc := C.CString(desc)
		err := C.eris_open_capture(e, cdesc)
		C.free(unsafe.Pointer(cdesc))
		if err < 0 {
			C.eris_close(e)
			C.free(unsafe.Pointer(e))
			return nil, fmt.Errorf("screen capture: %w", averr(err))
		}
		cname := C.CString(name)
		if roomy {
			e.roomy = 1
		}
		how := C.int(0)
		if byClock.Load() {
			how = 2
		}
		for {
			err = C.eris_open_encoder(e, cname, C.int(outW), C.int(outH), C.int(fps), C.int(kbps), how)
			if err >= 0 || how == 2 || name == "h264_nvenc" {
				break
			}
			how++ // an older card or driver may not take the newer settings
		}
		C.free(unsafe.Pointer(cname))
		if err < 0 {
			last = fmt.Errorf("%s: %w", name, averr(err))
			if seen[name] == 1 {
				log.Printf("encoder %s didn't open: %v", name, averr(err)) // why NVENC wasn't used, in diagnostics
			}
			C.eris_close(e)
			C.free(unsafe.Pointer(e))
			if seen[name] < 3 && (Hardware(chosen) || name == "h264_nvenc") {
				i-- // again
			}
			continue
		}
		if chosen != name {
			log.Printf("encoder: %s", name)
		}
		chosen = name
		enc := &Encoder{e: e, fps: fps, OutW: outW, OutH: outH, Name: name}
		enc.keys.roomy = roomy
		return enc, nil
	}
	return nil, fmt.Errorf("no H.264 encoder worked on this PC (last: %v)", last)
}

// Grab waits for the next captured screen.
func (enc *Encoder) Grab() error {
	if enc.keys.failed {
		return errNoKeyframe
	}
	if err := C.eris_grab(enc.e); err < 0 {
		return fmt.Errorf("capture: %w", averr(err))
	}
	return nil
}

// Encode encodes the last grab and returns the frame as Annex-B. The returned
// slice is only valid until the next call. key is true for a keyframe.
func (enc *Encoder) Encode() (au []byte, key bool, err error) {
	if k := enc.pending.Swap(0); k > 0 {
		C.eris_set_kbps(enc.e, C.int(k), C.int(enc.fps))
	}
	if enc.keys.ask(time.Now()) {
		enc.e.want_key = 1
	}
	r := C.eris_encode(enc.e)
	if r < 0 {
		return nil, false, fmt.Errorf("encode: %w", averr(r))
	}
	if r == 0 {
		return nil, false, nil
	}
	p := enc.e.out
	key = p.flags&C.AV_PKT_FLAG_KEY != 0
	enc.keys.after(key, time.Now())
	return unsafe.Slice((*byte)(unsafe.Pointer(p.data)), int(p.size)), key, nil
}

// SetKbps changes the bitrate from the next frame. Safe from any goroutine.
func (enc *Encoder) SetKbps(kbps int) { enc.pending.Store(int64(kbps)) }

// RequestKeyframe makes the next frame a keyframe.
func (enc *Encoder) RequestKeyframe() { enc.keys.want.Store(true) }

// Close stops capture and frees the encoder.
func (enc *Encoder) Close() {
	C.eris_close(enc.e)
	C.free(unsafe.Pointer(enc.e))
}
