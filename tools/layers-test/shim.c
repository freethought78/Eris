// Stands in front of NVIDIA's library to turn layers on in the real helper,
// for measuring only.
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include "nvEncodeAPI.h"
static PNVENCINITIALIZEENCODER real; static PNVENCRECONFIGUREENCODER rec;
static PNVENCLOCKBITSTREAM lck; static NVENCSTATUS NVENCAPI lk(void*e,NV_ENC_LOCK_BITSTREAM*b){NVENCSTATUS r=lck(e,b); if(b->pictureType==NV_ENC_PIC_TYPE_NONREF_P)b->pictureType=NV_ENC_PIC_TYPE_P; return r;}
static void on(NV_ENC_CONFIG*k){NV_ENC_CONFIG_H264*h=&k->encodeCodecConfig.h264Config; h->enableTemporalSVC=1;h->maxTemporalLayers=2;h->numTemporalLayers=2;h->disableSVCPrefixNalu=1;h->maxNumRefFrames=4;}
static NVENCSTATUS NVENCAPI init(void*e,NV_ENC_INITIALIZE_PARAMS*p){ if(p->encodeConfig)on(p->encodeConfig); NVENCSTATUS r=real(e,p); fprintf(stderr,"layers: on, %d\n",r); return r;}
static NVENCSTATUS NVENCAPI reconf(void*e,NV_ENC_RECONFIGURE_PARAMS*p){ if(p->reInitEncodeParams.encodeConfig)on(p->reInitEncodeParams.encodeConfig); return rec(e,p);}
static void*lib(void){static void*l; if(!l)l=dlopen("/usr/lib/x86_64-linux-gnu/libnvidia-encode.so.1",RTLD_NOW); return l;}
NVENCSTATUS NVENCAPI NvEncodeAPIGetMaxSupportedVersion(uint32_t*v){return ((NVENCSTATUS(*)(uint32_t*))dlsym(lib(),"NvEncodeAPIGetMaxSupportedVersion"))(v);}
NVENCSTATUS NVENCAPI NvEncodeAPICreateInstance(NV_ENCODE_API_FUNCTION_LIST*f){NVENCSTATUS r=((NVENCSTATUS(*)(void*))dlsym(lib(),"NvEncodeAPICreateInstance"))(f); real=f->nvEncInitializeEncoder; rec=f->nvEncReconfigureEncoder; f->nvEncInitializeEncoder=init; lck=f->nvEncLockBitstream; f->nvEncLockBitstream=lk; f->nvEncReconfigureEncoder=reconf; return r;}
