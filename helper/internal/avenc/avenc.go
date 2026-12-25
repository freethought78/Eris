//go:build linux

// Package avenc captures the screen and encodes it inside the program with
// FFmpeg's libraries: a snapshot of the screen (snap, below), then the first encoder that works
// on this PC: NVENC (NVIDIA), VA-API (AMD and Intel graphics) or x264 (the
// processor, any PC), as on Windows (avenc_windows.go).
// Unlike the ffmpeg program, it can change the bitrate between frames and
// make a keyframe on request. When the output is smaller than the capture
// (the quality ladder), the picture is uploaded to the graphics card and
// scaled there (hwupload_cuda, scale_cuda) before NVENC, so a smaller picture
// costs no extra copying or CPU time.
package avenc

/*
#cgo pkg-config: libavdevice libavformat libavfilter libavcodec libavutil x11 xext
#include <stdlib.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/extensions/XShm.h>
#include <sys/ipc.h>
#include <sys/shm.h>
#include <libavutil/time.h>
#include <libavdevice/avdevice.h>
#include <libavformat/avformat.h>
#include <libavcodec/avcodec.h>
#include <libavutil/imgutils.h>
#include <libavutil/opt.h>
#include <libavutil/hwcontext.h>
#include <libavfilter/avfilter.h>
#include <libavfilter/buffersrc.h>
#include <libavfilter/buffersink.h>

// eris_snap copies the screen (or one window) without tearing (DESIGN.md 16.67). Reading the screen takes
// 3 ms, some 18 ms while a game keeps the graphics card busy, and whatever is drawn meanwhile ends up in the
// same picture: that's what FFmpeg's x11grab does. Here the graphics card first copies the picture into a
// pixmap of ours, in one go, and that is read.
typedef struct {
	Display *d;
	Drawable src; // the screen's root window, or the shared window
	int x, y, w, h;
	int src_w, src_h, gone; // the source's size now; gone: hidden or closed
	Pixmap pix;
	GC gc;
	XShmSegmentInfo shm;
	XImage *im;
	AVBufferRef *buf;
	int64_t next, every; // when the next picture is due, microseconds
} eris_snap;

static int eris_snap_failed; // an X error since it was last cleared
static int (*eris_x_error_before)(Display *, XErrorEvent *);
static Display *eris_snap_display; // whose errors are ours: only one capture is open at a time
static int eris_x_error(Display *d, XErrorEvent *ev) {
	if (d == eris_snap_display) { eris_snap_failed = 1; return 0; }
	return eris_x_error_before ? eris_x_error_before(d, ev) : 0;
}

static void eris_buf_keep(void *opaque, uint8_t *data) {}

static void eris_snap_close(eris_snap *s) {
	if (!s) return;
	if (s->d) {
		if (s->pix) XFreePixmap(s->d, s->pix);
		if (s->gc) XFreeGC(s->d, s->gc);
		if (s->shm.shmaddr) { XShmDetach(s->d, &s->shm); XSync(s->d, False); }
		if (s->im) { s->im->data = NULL; XDestroyImage(s->im); }
		XCloseDisplay(s->d);
		if (eris_snap_display == s->d) eris_snap_display = NULL;
	}
	av_buffer_unref(&s->buf);
	if (s->shm.shmaddr) shmdt(s->shm.shmaddr);
	free(s);
}

// Opens it, or returns NULL where it can't be done like this (x11grab then does it).
static eris_snap *eris_snap_open(const char *display, unsigned long window, int x, int y, int w, int h, int fps) {
	if (w <= 0 || h <= 0 || fps <= 0) return NULL;
	eris_snap *s = calloc(1, sizeof *s);
	if (!s) return NULL;
	if (!(s->d = XOpenDisplay(display))) { free(s); return NULL; }
	eris_snap_display = s->d;
	eris_snap_failed = 0;
	int (*was)(Display *, XErrorEvent *) = XSetErrorHandler(eris_x_error);
	if (was != eris_x_error) eris_x_error_before = was;
	s->src = window ? (Drawable)window : DefaultRootWindow(s->d);
	s->x = x; s->y = y; s->w = w; s->h = h;
	s->every = 1000000 / fps;
	XWindowAttributes a;
	if (!XShmQueryExtension(s->d) || !XGetWindowAttributes(s->d, s->src, &a) || x + w > a.width || y + h > a.height) goto no;
	s->src_w = a.width; s->src_h = a.height;
	s->gone = window && a.map_state != IsViewable;
	XSelectInput(s->d, s->src, StructureNotifyMask); // told when it changes size, hides or closes
	s->im = XShmCreateImage(s->d, a.visual, a.depth, ZPixmap, NULL, &s->shm, w, h);
	if (!s->im || s->im->bits_per_pixel != 32 || s->im->byte_order != LSBFirst ||
	    s->im->red_mask != 0xff0000 || s->im->bytes_per_line != w * 4) goto no;
	int id = shmget(IPC_PRIVATE, (size_t)w * 4 * h, IPC_CREAT | 0600);
	if (id < 0) goto no;
	char *mem = shmat(id, NULL, 0);
	shmctl(id, IPC_RMID, NULL); // gone by itself once nobody holds it
	if (mem == (char *)-1) goto no;
	s->shm.shmid = id;
	s->shm.shmaddr = s->im->data = mem;
	s->shm.readOnly = False;
	if (!XShmAttach(s->d, &s->shm)) goto no;
	s->pix = XCreatePixmap(s->d, s->src, w, h, a.depth);
	XGCValues g = {.subwindow_mode = IncludeInferiors, .graphics_exposures = False};
	s->gc = XCreateGC(s->d, s->src, GCSubwindowMode | GCGraphicsExposures, &g);
	XSync(s->d, False);
	s->buf = av_buffer_create((uint8_t *)mem, (size_t)w * 4 * h, eris_buf_keep, NULL, AV_BUFFER_FLAG_READONLY);
	if (eris_snap_failed || !s->buf) goto no;
	s->next = av_gettime_relative();
	return s;
no:
	eris_snap_close(s);
	return NULL;
}

// Waits for the next picture's time and copies it. Returns 0, or an error when the source is gone or now smaller.
static int eris_snap_grab(eris_snap *s, AVPacket *to) {
	s->next += s->every;
	for (int64_t left; (left = s->next - av_gettime_relative()) > 0;) av_usleep(left);
	eris_snap_failed = 0;
	XCopyArea(s->d, s->src, s->pix, s->gc, s->x, s->y, s->w, s->h, 0, 0);
	Status ok = XShmGetImage(s->d, s->pix, s->im, 0, 0, AllPlanes);
	while (XPending(s->d)) {
		XEvent ev;
		XNextEvent(s->d, &ev);
		if (ev.type == ConfigureNotify && ev.xconfigure.window == s->src) {
			s->src_w = ev.xconfigure.width;
			s->src_h = ev.xconfigure.height;
		} else if (ev.type == UnmapNotify || ev.type == DestroyNotify) {
			s->gone = 1;
		} else if (ev.type == MapNotify) {
			s->gone = 0;
		}
	}
	if (!ok || eris_snap_failed || s->gone || s->x + s->w > s->src_w || s->y + s->h > s->src_h) return AVERROR(EIO);
	if (!(to->buf = av_buffer_ref(s->buf))) return AVERROR(ENOMEM);
	to->data = s->buf->data;
	to->size = s->w * 4 * s->h;
	return 0;
}

typedef struct {
	eris_snap *snap;     // the capture, or
	AVFormatContext *in; // x11grab, where that can't be done
	AVCodecContext *enc;
	AVPacket *cap;
	AVPacket *out;
	AVFrame *frame;
	int64_t n;
	int want_key;
	int roomy, by_clock; // keys.go
	// Scaling on the graphics card (only when the output is smaller).
	AVBufferRef *dev;
	AVFilterGraph *graph;
	AVFilterContext *src, *sink;
	AVFrame *scaled;
	int kind; // 0 NVENC, 1 VA-API, 2 x264 (software)
} eris_enc;

static int eris_capture_format(eris_enc *e) { return e->snap ? AV_PIX_FMT_BGR0 : e->in->streams[0]->codecpar->format; }

// Builds capture (bgr0) -> hwupload -> scale_vaapi=w:h:format=nv12 -> sink:
// VA-API takes the picture on the graphics card, converted and scaled there.
static int eris_open_vaapi(eris_enc *e, int cw, int ch, int w, int h, int fps) {
	int err = av_hwdevice_ctx_create(&e->dev, AV_HWDEVICE_TYPE_VAAPI, NULL, NULL, 0);
	if (err < 0) return err;
	e->graph = avfilter_graph_alloc();
	if (!e->graph) return AVERROR(ENOMEM);
	char args[256];
	snprintf(args, sizeof args, "video_size=%dx%d:pix_fmt=%d:time_base=1/%d:pixel_aspect=1/1",
	         cw, ch, eris_capture_format(e), fps);
	if ((err = avfilter_graph_create_filter(&e->src, avfilter_get_by_name("buffer"), "in", args, NULL, e->graph)) < 0) return err;
	if ((err = avfilter_graph_create_filter(&e->sink, avfilter_get_by_name("buffersink"), "out", NULL, NULL, e->graph)) < 0) return err;
	AVFilterContext *up, *scale;
	if ((err = avfilter_graph_create_filter(&up, avfilter_get_by_name("hwupload"), "up", NULL, NULL, e->graph)) < 0) return err;
	up->hw_device_ctx = av_buffer_ref(e->dev);
	snprintf(args, sizeof args, "w=%d:h=%d:format=nv12", w, h);
	if ((err = avfilter_graph_create_filter(&scale, avfilter_get_by_name("scale_vaapi"), "scale", args, NULL, e->graph)) < 0) return err;
	if ((err = avfilter_link(e->src, 0, up, 0)) < 0) return err;
	if ((err = avfilter_link(up, 0, scale, 0)) < 0) return err;
	if ((err = avfilter_link(scale, 0, e->sink, 0)) < 0) return err;
	if ((err = avfilter_graph_config(e->graph, NULL)) < 0) return err;
	e->scaled = av_frame_alloc();
	e->kind = 1;
	return 0;
}

// Builds capture (bgr0) -> scale=w:h -> yuv420p -> sink, on the processor,
// for x264.
static int eris_open_soft(eris_enc *e, int cw, int ch, int w, int h, int fps) {
	e->graph = avfilter_graph_alloc();
	if (!e->graph) return AVERROR(ENOMEM);
	char args[256];
	snprintf(args, sizeof args, "video_size=%dx%d:pix_fmt=%d:time_base=1/%d:pixel_aspect=1/1",
	         cw, ch, eris_capture_format(e), fps);
	int err;
	if ((err = avfilter_graph_create_filter(&e->src, avfilter_get_by_name("buffer"), "in", args, NULL, e->graph)) < 0) return err;
	if ((err = avfilter_graph_create_filter(&e->sink, avfilter_get_by_name("buffersink"), "out", NULL, NULL, e->graph)) < 0) return err;
	AVFilterContext *scale, *fmt;
	snprintf(args, sizeof args, "w=%d:h=%d:flags=fast_bilinear", w, h);
	if ((err = avfilter_graph_create_filter(&scale, avfilter_get_by_name("scale"), "scale", args, NULL, e->graph)) < 0) return err;
	if ((err = avfilter_graph_create_filter(&fmt, avfilter_get_by_name("format"), "fmt", "pix_fmts=yuv420p", NULL, e->graph)) < 0) return err;
	if ((err = avfilter_link(e->src, 0, scale, 0)) < 0) return err;
	if ((err = avfilter_link(scale, 0, fmt, 0)) < 0) return err;
	if ((err = avfilter_link(fmt, 0, e->sink, 0)) < 0) return err;
	if ((err = avfilter_graph_config(e->graph, NULL)) < 0) return err;
	e->scaled = av_frame_alloc();
	e->kind = 2;
	return 0;
}

// Undoes a scaler, so another encoder can be tried.
static void eris_drop_scaler(eris_enc *e) {
	if (e->graph) avfilter_graph_free(&e->graph);
	if (e->scaled) av_frame_free(&e->scaled);
	if (e->dev) av_buffer_unref(&e->dev);
	e->src = e->sink = NULL;
	e->kind = 0;
}

// Builds capture (bgr0) -> hwupload_cuda -> scale_cuda=w:h -> sink.
static int eris_open_scaler(eris_enc *e, int cw, int ch, int w, int h, int fps) {
	int err = av_hwdevice_ctx_create(&e->dev, AV_HWDEVICE_TYPE_CUDA, NULL, NULL, 0);
	if (err < 0) return err;
	e->graph = avfilter_graph_alloc();
	if (!e->graph) return AVERROR(ENOMEM);
	char args[256];
	snprintf(args, sizeof args, "video_size=%dx%d:pix_fmt=%d:time_base=1/%d:pixel_aspect=1/1",
	         cw, ch, eris_capture_format(e), fps);
	if ((err = avfilter_graph_create_filter(&e->src, avfilter_get_by_name("buffer"), "in", args, NULL, e->graph)) < 0) return err;
	if ((err = avfilter_graph_create_filter(&e->sink, avfilter_get_by_name("buffersink"), "out", NULL, NULL, e->graph)) < 0) return err;
	AVFilterContext *up, *scale;
	if ((err = avfilter_graph_create_filter(&up, avfilter_get_by_name("hwupload_cuda"), "up", NULL, NULL, e->graph)) < 0) return err;
	up->hw_device_ctx = av_buffer_ref(e->dev);
	snprintf(args, sizeof args, "w=%d:h=%d", w, h);
	if ((err = avfilter_graph_create_filter(&scale, avfilter_get_by_name("scale_cuda"), "scale", args, NULL, e->graph)) < 0) return err;
	if ((err = avfilter_link(e->src, 0, up, 0)) < 0) return err;
	if ((err = avfilter_link(up, 0, scale, 0)) < 0) return err;
	if ((err = avfilter_link(scale, 0, e->sink, 0)) < 0) return err;
	if ((err = avfilter_graph_config(e->graph, NULL)) < 0) return err;
	e->scaled = av_frame_alloc();
	return 0;
}

static void eris_verbose(void) { av_log_set_level(AV_LOG_VERBOSE); }

static int eris_open_capture(eris_enc *e, const char *url, const char *size, const char *fps, const char *window) {
	avdevice_register_all();
	const AVInputFormat *fmt = av_find_input_format("x11grab");
	if (!fmt) return AVERROR_DEMUXER_NOT_FOUND;
	AVDictionary *o = NULL;
	av_dict_set(&o, "framerate", fps, 0);
	if (size[0]) av_dict_set(&o, "video_size", size, 0);
	if (window[0]) av_dict_set(&o, "window_id", window, 0);
	av_dict_set(&o, "draw_mouse", "0", 0);
	int err = avformat_open_input(&e->in, url, fmt, &o);
	av_dict_free(&o);
	return err;
}

static int eris_capture_w(eris_enc *e) { return e->in->streams[0]->codecpar->width; }
static int eris_capture_h(eris_enc *e) { return e->in->streams[0]->codecpar->height; }

// The encoder's buffer, in bits: how much bigger than the others one picture may be (keys.go).
static int eris_room(int64_t bps, int fps, int roomy) {
	return (int)(roomy && fps > 8 ? bps / 8 : bps / fps);
}

static int eris_open_encoder(eris_enc *e, const char *name, int w, int h, int fps, int kbps) {
	const AVCodec *codec = avcodec_find_encoder_by_name(name);
	if (!codec) return AVERROR_ENCODER_NOT_FOUND;
	AVCodecContext *c = avcodec_alloc_context3(codec);
	c->width = w;
	c->height = h;
	if (e->kind == 1) { // VA-API surfaces from the graph
		c->pix_fmt = AV_PIX_FMT_VAAPI;
		c->sw_pix_fmt = AV_PIX_FMT_NV12;
		c->hw_frames_ctx = av_buffer_ref(av_buffersink_get_hw_frames_ctx(e->sink));
	} else if (e->kind == 2) {
		c->pix_fmt = AV_PIX_FMT_YUV420P;
	} else if (e->sink) { // scaled on the graphics card: NVENC reads the CUDA frames there
		c->pix_fmt = AV_PIX_FMT_CUDA;
		c->sw_pix_fmt = eris_capture_format(e);
		c->hw_frames_ctx = av_buffer_ref(av_buffersink_get_hw_frames_ctx(e->sink));
	} else {
		c->pix_fmt = eris_capture_format(e); // NVENC takes the captured BGR0 directly
	}
	c->time_base = (AVRational){1, fps};
	c->framerate = (AVRational){fps, 1};
	c->bit_rate = (int64_t)kbps * 1000;
	c->rc_max_rate = c->bit_rate;
	c->rc_buffer_size = eris_room(c->bit_rate, fps, e->roomy);
	c->gop_size = fps;                             // intra-refresh period
	c->max_b_frames = 0;
	// Each frame in slices (ERIS_SLICES, default 4), so a player that decodes
	// in software can decode them on several cores at once, with no added
	// delay (unlike decoding several frames at once). Costs a little
	// compression.
	const char *sl = getenv("ERIS_SLICES");
	c->slices = sl ? atoi(sl) : 4;
	AVDictionary *o = NULL;
	if (e->kind == 1) { // VA-API: steady bitrate, nothing held back
		av_dict_set(&o, "rc_mode", "CBR", 0);
		av_dict_set(&o, "async_depth", "1", 0);
		// No intra refresh here. Keyframes come when asked for; one an hour at the least, as the times in the
		// stream are counted from the last (24 bits of them).
		c->gop_size = e->by_clock ? 2 * fps : 3600 * fps;
	} else if (e->kind == 2) { // x264: the fastest settings, nothing held back
		av_dict_set(&o, "preset", "ultrafast", 0);
		av_dict_set(&o, "tune", "zerolatency", 0);
		av_dict_set(&o, "intra-refresh", "1", 0);
		av_dict_set(&o, "forced-idr", "1", 0);
		c->slices = 0; // zerolatency already splits frames for its threads
	} else {
		av_dict_set(&o, "preset", "p1", 0);
		av_dict_set(&o, "tune", "ull", 0);
		av_dict_set(&o, "rc", "cbr", 0);
		av_dict_set(&o, "profile", "high", 0);
		av_dict_set(&o, "zerolatency", "1", 0);
		av_dict_set(&o, "delay", "0", 0);
		av_dict_set(&o, "rc-lookahead", "0", 0);
		av_dict_set(&o, "intra-refresh", "1", 0);
		av_dict_set(&o, "forced-idr", "1", 0);
	}
	int err = avcodec_open2(c, codec, &o);
	av_dict_free(&o);
	if (err < 0) { avcodec_free_context(&c); return err; }
	e->enc = c;
	e->cap = av_packet_alloc();
	e->out = av_packet_alloc();
	e->frame = av_frame_alloc();
	return 0;
}

// Waits for the next captured screen. Returns 0 or an error.
static int eris_grab(eris_enc *e) {
	av_packet_unref(e->cap);
	if (e->snap) return eris_snap_grab(e->snap, e->cap);
	return av_read_frame(e->in, e->cap);
}

// Encodes the last grab. Returns 1 with a packet in e->out, 0 if the encoder
// gave nothing yet, <0 on error.
static int eris_encode(eris_enc *e, int cw, int ch) {
	AVFrame *f = e->frame;
	AVCodecContext *c = e->enc;
	av_frame_unref(f);
	int capfmt = eris_capture_format(e);
	f->format = capfmt;
	f->width = cw;
	f->height = ch;
	int err = av_image_fill_arrays(f->data, f->linesize, e->cap->data, capfmt, cw, ch, 1);
	if (err < 0) return err;
	f->pts = e->n++;
	if (e->sink) {
		// The capture's own buffer, shared rather than copied, then up to the
		// graphics card and scaled there.
		f->buf[0] = av_buffer_ref(e->cap->buf);
		if ((err = av_buffersrc_add_frame_flags(e->src, f, AV_BUFFERSRC_FLAG_KEEP_REF)) < 0) return err;
		av_frame_unref(e->scaled);
		if ((err = av_buffersink_get_frame(e->sink, e->scaled)) < 0) return err;
		f = e->scaled;
	}
	if (e->want_key) { f->pict_type = AV_PICTURE_TYPE_I; e->want_key = 0; }
	err = avcodec_send_frame(c, f);
	if (err < 0) return err;
	av_packet_unref(e->out);
	err = avcodec_receive_packet(c, e->out);
	if (err == AVERROR(EAGAIN)) return 0;
	return err < 0 ? err : 1;
}

static void eris_set_kbps(eris_enc *e, int kbps, int fps) {
	// NVENC applies a changed bitrate at the next frame.
	e->enc->bit_rate = (int64_t)kbps * 1000;
	e->enc->rc_max_rate = e->enc->bit_rate;
	e->enc->rc_buffer_size = eris_room(e->enc->bit_rate, fps, e->roomy);
}

static void eris_close(eris_enc *e) {
	if (e->enc) avcodec_free_context(&e->enc);
	if (e->graph) avfilter_graph_free(&e->graph);
	if (e->scaled) av_frame_free(&e->scaled);
	if (e->dev) av_buffer_unref(&e->dev);
	if (e->in) avformat_close_input(&e->in);
	av_packet_free(&e->cap);
	av_packet_free(&e->out);
	av_frame_free(&e->frame);
	eris_snap_close(e->snap); // last: the pictures above were in its memory
	e->snap = NULL;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

// Encoder captures and encodes one screen region.
type Encoder struct {
	e          *C.eris_enc
	fps        int
	capW, capH int          // the captured region
	OutW, OutH int          // the encoded picture
	Name       string       // the encoder that worked (h264_nvenc, h264_vaapi, libx264)
	pending    atomic.Int64 // bitrate to apply before the next frame, 0 = none
	keys       keys
}

func averr(code C.int) error {
	var buf [128]C.char
	C.av_strerror(code, &buf[0], C.size_t(len(buf)))
	return errors.New(C.GoString(&buf[0]))
}

// New opens capture of display (":0") at the region (w x h at x,y) and an
// encoder for it, encoding at outW x outH (scaled on the graphics card when
// smaller; 0 = the region's size). roomy: nobody plays with a controller, so
// keyframes get the room they need (keys.go).
func New(display string, w, h, x, y, outW, outH, fps, kbps int, encoder string, roomy bool) (*Encoder, error) {
	if outW <= 0 || outH <= 0 {
		outW, outH = w, h
	}
	if os.Getenv("ERIS_AVLOG") == "verbose" {
		C.eris_verbose()
	}
	e := (*C.eris_enc)(C.calloc(1, C.size_t(unsafe.Sizeof(C.eris_enc{}))))
	if roomy {
		e.roomy = 1
	}
	if byClock.Load() {
		e.by_clock = 1
	}
	where, win := fmt.Sprintf("%s+%d,%d", display, x, y), ""
	if Window != 0 {
		where, win = display, fmt.Sprint(Window) // the window's own picture, from its corner
	}
	url := C.CString(where)
	size := C.CString(fmt.Sprintf("%dx%d", w, h))
	cfps := C.CString(fmt.Sprint(fps))
	cwin := C.CString(win)
	defer func() {
		for _, p := range []*C.char{url, size, cfps, cwin} {
			C.free(unsafe.Pointer(p))
		}
	}()
	cdisplay := C.CString(display)
	defer C.free(unsafe.Pointer(cdisplay))
	if os.Getenv("ERIS_CAPTURE") != "x11grab" { // (to compare the two)
		if Window != 0 {
			x, y = 0, 0
		}
		e.snap = C.eris_snap_open(cdisplay, C.ulong(Window), C.int(x), C.int(y), C.int(w), C.int(h), C.int(fps))
	}
	if e.snap == nil {
		if err := C.eris_open_capture(e, url, size, cfps, cwin); err < 0 {
			C.eris_close(e)
			C.free(unsafe.Pointer(e))
			return nil, fmt.Errorf("open capture: %w", averr(err))
		}
	}
	// The encoder asked for first (as a name, or "nvenc", "vaapi", "x264"),
	// then the others in order: whichever this PC can run.
	try := []string{}
	switch encoder {
	case "", "auto":
	case "nvenc":
		try = append(try, "h264_nvenc")
	case "vaapi":
		try = append(try, "h264_vaapi")
	case "x264":
		try = append(try, "libx264")
	default:
		try = append(try, encoder)
	}
	for _, n := range encoders {
		if len(try) == 0 || try[0] != n {
			try = append(try, n)
		}
	}
	// Once the graphics card's encoder has worked, only it: a new picture
	// size never drops to the processor (it's tried again, then it's an
	// error). And NVENC gets a few tries first, as a busy driver can refuse
	// a moment.
	if Hardware(chosen) {
		try = []string{chosen, chosen, chosen}
	} else if try[0] == "h264_nvenc" {
		try = append([]string{"h264_nvenc", "h264_nvenc"}, try...)
	}
	var errs []string
	for i, n := range try {
		if i > 0 && n == try[i-1] {
			time.Sleep(200 * time.Millisecond)
		}
		var err C.int
		switch n {
		case "h264_vaapi":
			err = C.eris_open_vaapi(e, C.int(w), C.int(h), C.int(outW), C.int(outH), C.int(fps))
		case "libx264":
			err = C.eris_open_soft(e, C.int(w), C.int(h), C.int(outW), C.int(outH), C.int(fps))
		default:
			if outW != w || outH != h {
				err = C.eris_open_scaler(e, C.int(w), C.int(h), C.int(outW), C.int(outH), C.int(fps))
			}
		}
		if err >= 0 {
			cn := C.CString(n)
			err = C.eris_open_encoder(e, cn, C.int(outW), C.int(outH), C.int(fps), C.int(kbps))
			C.free(unsafe.Pointer(cn))
			if err >= 0 {
				if n != try[0] {
					log.Printf("encoder: %s (%s)", n, strings.Join(errs, "; "))
				}
				chosen = n
				enc := &Encoder{e: e, fps: fps, capW: w, capH: h, OutW: outW, OutH: outH, Name: n}
				enc.keys.roomy = roomy
				return enc, nil
			}
		}
		errs = append(errs, fmt.Sprintf("%s: %v", n, averr(err)))
		C.eris_drop_scaler(e)
	}
	C.eris_close(e)
	C.free(unsafe.Pointer(e))
	return nil, fmt.Errorf("no H.264 encoder worked on this PC (%s)", strings.Join(errs, "; "))
}

// encoders, in the order tried: the graphics card's, then the processor.
var encoders = []string{"h264_nvenc", "h264_vaapi", "libx264"}

// Window, when set, is the one window captured (an X11 window id, as
// Electron's window sources give it) instead of a region of the screen.
var Window uint64

// WindowSize is Window's size now, as capture sees it.
func WindowSize(display string) (int, int, error) {
	e := (*C.eris_enc)(C.calloc(1, C.size_t(unsafe.Sizeof(C.eris_enc{}))))
	defer C.free(unsafe.Pointer(e))
	url, size, cfps, cwin := C.CString(display), C.CString(""), C.CString("5"), C.CString(fmt.Sprint(Window))
	defer func() {
		for _, p := range []*C.char{url, size, cfps, cwin} {
			C.free(unsafe.Pointer(p))
		}
	}()
	if err := C.eris_open_capture(e, url, size, cfps, cwin); err < 0 {
		C.eris_close(e)
		return 0, 0, fmt.Errorf("window %d: %w", Window, averr(err))
	}
	w, h := int(C.eris_capture_w(e)), int(C.eris_capture_h(e))
	C.eris_close(e)
	return w, h, nil
}

// chosen is the encoder that worked, for the next open (a new picture size).
var chosen string

// Hardware says whether an encoder runs on the graphics card.
func Hardware(name string) bool {
	return name != "" && name != "libx264" && name != "h264_mf_sw"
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
	r := C.eris_encode(enc.e, C.int(enc.capW), C.int(enc.capH))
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
// Through FFmpeg, NVENC makes that frame a keyframe; with the small rate
// buffer it stays the size of a normal frame, so it costs a moment of
// sharpness, not a burst of data.
func (enc *Encoder) SetKbps(kbps int) { enc.pending.Store(int64(kbps)) }

// RequestKeyframe makes the next frame a keyframe (for a new viewer, or after
// heavy loss).
func (enc *Encoder) RequestKeyframe() { enc.keys.want.Store(true) }

// Close stops capture and frees the encoder.
func (enc *Encoder) Close() {
	C.eris_close(enc.e)
	C.free(unsafe.Pointer(enc.e))
}
