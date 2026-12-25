// Copies the screen and counts copies that hold parts of more than one picture, and how many parts.
//   grab HOW DISPLAY W H FPS SECONDS WINDOW|0
// HOW: ffmpeg   straight from the screen, as Eris did to 0.25.0 (FFmpeg's x11grab does this)
//      snapshot the graphics card copies the screen into a pixmap in one go, then that is read
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include <X11/extensions/XShm.h>
#include <sys/ipc.h>
#include <sys/shm.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
static double now(){struct timespec t;clock_gettime(CLOCK_MONOTONIC,&t);return t.tv_sec+t.tv_nsec/1e9;}
static int cmp(const void*a,const void*b){double d=*(double*)a-*(double*)b;return d<0?-1:d>0;}
int main(int c,char**v){int snap=!strcmp(v[1],"snapshot"),W=atoi(v[3]),H=atoi(v[4]);double fps=atof(v[5]),secs=atof(v[6]);
 Display*d=XOpenDisplay(v[2]);if(!d)return 1;Window root=DefaultRootWindow(d);Drawable src=atol(v[7])?(Drawable)atol(v[7]):root;
 XWindowAttributes a;XGetWindowAttributes(d,src,&a);if(src!=root){W=a.width;H=a.height;}
 XShmSegmentInfo s;XImage*im=XShmCreateImage(d,a.visual,a.depth,ZPixmap,NULL,&s,W,H);
 s.shmid=shmget(IPC_PRIVATE,im->bytes_per_line*H,IPC_CREAT|0600);s.shmaddr=im->data=shmat(s.shmid,0,0);s.readOnly=False;XShmAttach(d,&s);XSync(d,0);shmctl(s.shmid,IPC_RMID,0);
 Pixmap px=XCreatePixmap(d,src,W,H,a.depth);XGCValues g;g.subwindow_mode=IncludeInferiors;g.graphics_exposures=False;GC gc=XCreateGC(d,src,GCSubwindowMode|GCGraphicsExposures,&g);
 int n=0,torn=0,same=0,last=-1,parts[6]={0},cap=(int)(fps*secs)+2;double*ms=calloc(cap,sizeof*ms),t0=now(),next=t0;
 while(now()-t0<secs&&n<cap){double w=next-now();if(w>0){struct timespec z={0,(long)(w*1e9)};nanosleep(&z,0);}else next=now();next+=1/fps;
  double q=now();
  if(snap){XCopyArea(d,src,px,gc,0,0,W,H,0,0);XShmGetImage(d,px,im,0,0,AllPlanes);}else XShmGetImage(d,src,im,0,0,AllPlanes);
  ms[n]=(now()-q)*1000;
  int first=-1,cur=-1,cuts=0,rows=0;
  for(int y=0;y<H;y+=4){const unsigned char*r=(unsigned char*)im->data+(long)y*im->bytes_per_line;int x=-1;
   for(int k=0;k<W;k+=16)if(r[k*4+1]>150){x=k;break;}
   if(x<0)continue;rows++;if(first<0)first=x;if(cur>=0&&x!=cur)cuts++;cur=x;}
  if(rows<H/8)continue;
  n++;if(cuts)torn++;parts[cuts>5?5:cuts]++;if(first==last&&!cuts)same++;last=cur;}
 double t=now()-t0;qsort(ms,n,sizeof*ms,cmp);
 printf("%-8s %s %dx%d at %3.0f fps: %3d copies, TORN %3d = %5.1f%%; pieces 1:%d 2:%d 3:%d 4:%d 5:%d 6+:%d; unchanged %d; %.1f ms a copy (slowest 5%%: %.1f)\n",v[1],src==root?"screen":"window",W,H,fps,n,torn,n?100.*torn/n:0,parts[0],parts[1],parts[2],parts[3],parts[4],parts[5],same,n?ms[n/2]:0,n?ms[n*95/100]:0);
 return 0;}
