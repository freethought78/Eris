// NVENC straight: Eris's settings, with 1 or 2 layers of frame rate, and
// optionally switching to 2 half way. Input NV12 1920x1080 frames on stdin.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>
#include <dlfcn.h>
#include "nvEncodeAPI.h"
typedef int (*f_init)(unsigned); typedef int (*f_dev)(int*,int); typedef int (*f_ctx)(void**,unsigned,int);
static double ms(void){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return t.tv_sec*1e3+t.tv_nsec/1e6;}
static int cmp(const void*a,const void*b){double x=*(double*)a-*(double*)b;return x<0?-1:x>0;}
#define W 1920
#define HH 1080
int main(int c,char**v){
  int layers=atoi(v[1]), kbps=atoi(v[2]), sw=atoi(v[3]), refresh=atoi(v[4]); FILE*out=fopen(v[5],"wb"); int fps=60;
  void*cu=dlopen("libcuda.so.1",RTLD_NOW),*nv=dlopen("libnvidia-encode.so.1",RTLD_NOW); void*ctx; int dev;
  ((f_init)dlsym(cu,"cuInit"))(0); ((f_dev)dlsym(cu,"cuDeviceGet"))(&dev,0); ((f_ctx)dlsym(cu,"cuCtxCreate_v2"))(&ctx,0,dev);
  NV_ENCODE_API_FUNCTION_LIST f={NV_ENCODE_API_FUNCTION_LIST_VER}; ((NVENCSTATUS(*)(void*))dlsym(nv,"NvEncodeAPICreateInstance"))(&f);
  NV_ENC_OPEN_ENCODE_SESSION_EX_PARAMS o={NV_ENC_OPEN_ENCODE_SESSION_EX_PARAMS_VER}; o.device=ctx;o.deviceType=NV_ENC_DEVICE_TYPE_CUDA;o.apiVersion=NVENCAPI_VERSION;
  void*e; int r=f.nvEncOpenEncodeSessionEx(&o,&e); if(r){printf("open %d\n",r);return 1;}
  GUID id=NV_ENC_CODEC_H264_GUID; NV_ENC_CAPS_PARAM cp={NV_ENC_CAPS_PARAM_VER}; int svc=0,maxl=0;
  cp.capsToQuery=NV_ENC_CAPS_SUPPORT_TEMPORAL_SVC; f.nvEncGetEncodeCaps(e,id,&cp,&svc); cp.capsToQuery=NV_ENC_CAPS_NUM_MAX_TEMPORAL_LAYERS; f.nvEncGetEncodeCaps(e,id,&cp,&maxl);
  NV_ENC_PRESET_CONFIG pc={NV_ENC_PRESET_CONFIG_VER,0,{NV_ENC_CONFIG_VER}};
  f.nvEncGetEncodePresetConfigEx(e,id,NV_ENC_PRESET_P1_GUID,NV_ENC_TUNING_INFO_ULTRA_LOW_LATENCY,&pc); NV_ENC_CONFIG k=pc.presetCfg;
  k.profileGUID=NV_ENC_H264_PROFILE_HIGH_GUID; k.gopLength=NVENC_INFINITE_GOPLENGTH; k.frameIntervalP=1;
  k.rcParams.rateControlMode=NV_ENC_PARAMS_RC_CBR; k.rcParams.averageBitRate=k.rcParams.maxBitRate=kbps*1000; k.rcParams.vbvBufferSize=k.rcParams.vbvInitialDelay=kbps*1000/fps; k.rcParams.zeroReorderDelay=1;
  NV_ENC_CONFIG_H264*h=&k.encodeCodecConfig.h264Config; h->idrPeriod=NVENC_INFINITE_GOPLENGTH; h->repeatSPSPPS=1; h->sliceMode=3; h->sliceModeData=4; h->outputAUD=0;
  if(refresh){h->enableIntraRefresh=1;h->intraRefreshPeriod=60;h->intraRefreshCnt=59;}
  if(layers>1||sw){h->enableTemporalSVC=1;h->maxTemporalLayers=2;h->numTemporalLayers=sw?1:layers;h->disableSVCPrefixNalu=1;h->maxNumRefFrames=atoi(getenv("REFS")?getenv("REFS"):"4");}
  NV_ENC_INITIALIZE_PARAMS p={NV_ENC_INITIALIZE_PARAMS_VER}; p.encodeGUID=id;p.presetGUID=NV_ENC_PRESET_P1_GUID;p.tuningInfo=NV_ENC_TUNING_INFO_ULTRA_LOW_LATENCY;p.encodeWidth=p.darWidth=W;p.encodeHeight=p.darHeight=HH;p.frameRateNum=fps;p.frameRateDen=1;p.enablePTD=1;p.encodeConfig=&k;
  r=f.nvEncInitializeEncoder(e,&p); if(r){printf("init %d: %s\n",r,f.nvEncGetLastErrorString(e));return 1;}
  NV_ENC_CREATE_INPUT_BUFFER ib={NV_ENC_CREATE_INPUT_BUFFER_VER}; ib.width=W;ib.height=HH;ib.bufferFmt=NV_ENC_BUFFER_FORMAT_NV12; r=f.nvEncCreateInputBuffer(e,&ib); if(r){printf("in %d\n",r);return 1;}
  NV_ENC_CREATE_BITSTREAM_BUFFER bb={NV_ENC_CREATE_BITSTREAM_BUFFER_VER}; f.nvEncCreateBitstreamBuffer(e,&bb);
  static unsigned char y[W*HH*3/2]; static double T[100000]; int n=0; double swms=0;
  while(fread(y,1,sizeof y,stdin)==sizeof y){
    if(sw&&n==sw){h->numTemporalLayers=2; NV_ENC_RECONFIGURE_PARAMS rp={NV_ENC_RECONFIGURE_PARAMS_VER}; rp.reInitEncodeParams=p; double t=ms(); r=f.nvEncReconfigureEncoder(e,&rp); swms=ms()-t; printf("switching on: %s (%.2f ms)  ",r?f.nvEncGetLastErrorString(e):"accepted",swms);}
    NV_ENC_LOCK_INPUT_BUFFER l={NV_ENC_LOCK_INPUT_BUFFER_VER}; l.inputBuffer=ib.inputBuffer; f.nvEncLockInputBuffer(e,&l);
    for(int i=0;i<HH*3/2;i++)memcpy((char*)l.bufferDataPtr+i*l.pitch,y+i*W,W); f.nvEncUnlockInputBuffer(e,ib.inputBuffer);
    NV_ENC_PIC_PARAMS q={NV_ENC_PIC_PARAMS_VER}; q.inputWidth=W;q.inputHeight=HH;q.inputPitch=l.pitch;q.inputBuffer=ib.inputBuffer;q.outputBitstream=bb.bitstreamBuffer;q.bufferFmt=ib.bufferFmt;q.pictureStruct=NV_ENC_PIC_STRUCT_FRAME;q.frameIdx=n;q.inputTimeStamp=n; if(n==0)q.encodePicFlags=NV_ENC_PIC_FLAG_FORCEIDR;
    double t=ms(); r=f.nvEncEncodePicture(e,&q); if(r){printf("frame %d: %d %s\n",n,r,f.nvEncGetLastErrorString(e));return 1;}
    NV_ENC_LOCK_BITSTREAM b={NV_ENC_LOCK_BITSTREAM_VER}; b.outputBitstream=bb.bitstreamBuffer; f.nvEncLockBitstream(e,&b); T[n++]=ms()-t;
    fwrite(b.bitstreamBufferPtr,1,b.bitstreamSizeInBytes,out); f.nvEncUnlockBitstream(e,bb.bitstreamBuffer);
  }
  fclose(out); f.nvEncDestroyInputBuffer(e,ib.inputBuffer); f.nvEncDestroyBitstreamBuffer(e,bb.bitstreamBuffer); f.nvEncDestroyEncoder(e); qsort(T,n,sizeof(double),cmp); printf("card: layers yes=%d most=%d; encoding a frame %.2f ms (95%% %.2f, worst %.2f)\n",svc,maxl,T[n/2],T[n*95/100],T[n-1]); fflush(stdout); _exit(0);
}
