// Reads W x H grey pictures and counts those with the bar in more than one place.
#include <stdio.h>
#include <stdlib.h>
int main(int c,char**v){int W=atoi(v[1]),H=atoi(v[2]);unsigned char*b=malloc(W*H);int n=0,t=0,p[6]={0};
 while(fread(b,1,W*H,stdin)==(size_t)W*H){int cur=-1,cuts=0,rows=0;for(int y=0;y<H;y+=3){int x=-1;for(int k=0;k<W;k++)if(b[y*W+k]>110){x=k;break;}if(x<0)continue;rows++;if(cur>=0&&abs(x-cur)>3)cuts++;cur=x;}
  if(rows<H/12)continue;n++;t+=cuts>0;p[cuts>5?5:cuts]++;}
 printf("  shown to the watcher: %d pictures, TORN %d = %.1f%%; pieces 1:%d 2:%d 3:%d 4:%d 5:%d 6+:%d\n",n,t,n?100.*t/n:0,p[0],p[1],p[2],p[3],p[4],p[5]);}
