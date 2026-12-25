// A full-screen dark window with one bar gliding sideways, drawn as a game draws (OpenGL). bar SECONDS VSYNC W H
#include <SDL2/SDL.h>
#include <SDL2/SDL_syswm.h>
#include <SDL2/SDL_opengl.h>
#include <stdio.h>
#include <stdlib.h>
int main(int c,char**v){double secs=atof(v[1]);int vs=atoi(v[2]),W=atoi(v[3]),H=atoi(v[4]);
 SDL_SetHint(SDL_HINT_VIDEO_X11_NET_WM_BYPASS_COMPOSITOR,"0");
 if(SDL_Init(SDL_INIT_VIDEO)){fprintf(stderr,"%s\n",SDL_GetError());return 1;}
 SDL_Window*w=SDL_CreateWindow("Eris tearing test",0,0,W,H,SDL_WINDOW_OPENGL|SDL_WINDOW_BORDERLESS|(getenv("NOFS")?0:SDL_WINDOW_FULLSCREEN_DESKTOP));
 if(!w){fprintf(stderr,"%s\n",SDL_GetError());return 1;}
 SDL_GLContext g=SDL_GL_CreateContext(w);SDL_GL_SetSwapInterval(vs);SDL_ShowCursor(0);
 SDL_SysWMinfo i;SDL_VERSION(&i.version);SDL_GetWindowWMInfo(w,&i);printf("%lu\n",(unsigned long)i.info.x11.window);fflush(stdout);
 Uint64 f=SDL_GetPerformanceFrequency(),t0=SDL_GetPerformanceCounter();long n=0;double t=0;int gw,gh;
 while(t<secs){SDL_Event e;while(SDL_PollEvent(&e))if(e.type==SDL_KEYDOWN||e.type==SDL_QUIT||e.type==SDL_MOUSEBUTTONDOWN)goto end;
  SDL_GL_GetDrawableSize(w,&gw,&gh);glViewport(0,0,gw,gh);glDisable(GL_SCISSOR_TEST);glClearColor(.12,.12,.14,1);glClear(GL_COLOR_BUFFER_BIT);
  glEnable(GL_SCISSOR_TEST);glScissor((n*16)%gw,0,32,gh);glClearColor(.75,.75,.75,1);glClear(GL_COLOR_BUFFER_BIT);
  if(vs&&t>13){SDL_GL_SetSwapInterval(0);vs=0;fprintf(stderr,"with vsync: %.1f frames a second\n",n/t);}if(!vs)SDL_Delay(4);SDL_GL_SwapWindow(w);n++;t=(double)(SDL_GetPerformanceCounter()-t0)/f;}
end: fprintf(stderr,"bar: %dx%d, %.1f frames a second for %.1f s, %s\n",gw,gh,n/t,t,(char*)glGetString(GL_RENDERER));SDL_Quit();return 0;}
