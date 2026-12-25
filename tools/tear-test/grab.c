// Copies the screen as Eris does (FFmpeg's x11grab) and counts copies holding parts of two pictures. grab DISPLAY W H FPS SECONDS WINDOW|0
#include <libavdevice/avdevice.h>
#include <libavformat/avformat.h>
#include <stdio.h>
#include <stdlib.h>
#include <time.h>
static double now(){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return t.tv_sec+t.tv_nsec/1e9;}
int main(int c,char**v){int W=atoi(v[2]),H=atoi(v[3]);double secs=atof(v[5]);avdevice_register_all();
 AVFormatContext*in=NULL;AVDictionary*o=NULL;char s[32];snprintf(s,32,"%dx%d",W,H);
 av_dict_set(&o,"framerate",v[4],0);av_dict_set(&o,"draw_mouse","0",0);
 if(atol(v[6]))av_dict_set(&o,"window_id",v[6],0);else av_dict_set(&o,"video_size",s,0);
 if(avformat_open_input(&in,v[1],av_find_input_format("x11grab"),&o)<0){puts("can't capture");return 1;}
 W=in->streams[0]->codecpar->width;H=in->streams[0]->codecpar->height;
 AVPacket*p=av_packet_alloc();int n=0,torn=0,none=0,same=0,last=-1,hist[8]={0};double t0=now();
 while(now()-t0<secs&&av_read_frame(in,p)>=0){const uint8_t*d=p->data;int st=p->size/H,first=-1,cur=-1,cuts=0,cut=0,rows=0;
  for(int y=0;y<H;y+=4){const uint8_t*r=d+(long)y*st;int x=-1;
   for(int k=0;k<W;k+=16)if(r[k*4+1]>150&&(k+16>=W||r[(k+15)*4+1]>150||1)){x=k;break;}
   if(x<0)continue;rows++;if(first<0)first=x;if(cur>=0&&x!=cur){cuts++;cut=y;}cur=x;}
  if(rows<H/8)none++;else{n++;if(cuts){torn++;hist[cut*8/H]++;}if(first==last&&!cuts)same++;last=cur;}
  av_packet_unref(p);}
 double t=now()-t0;printf("%dx%d at %s fps, %s: %d copies (%.0f/s), TORN %d = %.1f%%, unchanged %d, no bar %d; where (top to bottom):",W,H,v[4],atol(v[6])?"window":"screen",n,n/t,torn,n?100.*torn/n:0,same,none);
 for(int i=0;i<8;i++)printf(" %d",hist[i]);puts("");return 0;}
