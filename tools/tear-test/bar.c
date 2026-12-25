// LOAD=N: N heavy passes a picture first, for a graphics card as busy as with a demanding game.
// A full-screen dark window with one bar gliding sideways, drawn as a game draws (OpenGL). bar SECONDS VSYNC W H
#include <SDL2/SDL.h>
#include <SDL2/SDL_syswm.h>
#define GL_GLEXT_PROTOTYPES
#include <SDL2/SDL_opengl.h>
#include <SDL2/SDL_opengl_glext.h>
#include <stdio.h>
#include <stdlib.h>
static GLuint heavy(){const char*f="void main(){vec2 p=gl_FragCoord.xy*.001;float a=0.;for(int i=0;i<60;i++){a+=sin(p.x*float(i)+a)*cos(p.y+a);}gl_FragColor=vec4(.1+.0001*a);}";
 GLuint s=glCreateShader(GL_FRAGMENT_SHADER);glShaderSource(s,1,&f,0);glCompileShader(s);GLuint p=glCreateProgram();glAttachShader(p,s);glLinkProgram(p);return p;}
int main(int c,char**v){double secs=atof(v[1]);int vs=atoi(v[2]),W=atoi(v[3]),H=atoi(v[4]);
 SDL_SetHint(SDL_HINT_VIDEO_X11_NET_WM_BYPASS_COMPOSITOR,"0");
 if(SDL_Init(SDL_INIT_VIDEO)){fprintf(stderr,"%s\n",SDL_GetError());return 1;}
 SDL_Window*w=SDL_CreateWindow("Eris tearing test",0,0,W,H,SDL_WINDOW_OPENGL|SDL_WINDOW_BORDERLESS|(getenv("NOFS")?0:SDL_WINDOW_FULLSCREEN_DESKTOP));
 if(!w){fprintf(stderr,"%s\n",SDL_GetError());return 1;}
 SDL_GLContext g=SDL_GL_CreateContext(w);SDL_GL_SetSwapInterval(vs);SDL_ShowCursor(0);
 SDL_SysWMinfo i;SDL_VERSION(&i.version);SDL_GetWindowWMInfo(w,&i);printf("%lu\n",(unsigned long)i.info.x11.window);fflush(stdout);
 double off=getenv("OFF")?atof(getenv("OFF")):0;int load=getenv("LOAD")?atoi(getenv("LOAD")):0;GLuint hp=load?heavy():0;Uint64 f=SDL_GetPerformanceFrequency(),t0=SDL_GetPerformanceCounter();long n=0;double t=0;int gw,gh;
 while(t<secs){SDL_Event e;while(SDL_PollEvent(&e))if(e.type==SDL_KEYDOWN||e.type==SDL_QUIT||e.type==SDL_MOUSEBUTTONDOWN)goto end;
  SDL_GL_GetDrawableSize(w,&gw,&gh);glViewport(0,0,gw,gh);glDisable(GL_SCISSOR_TEST);if(load){glUseProgram(hp);for(int k=0;k<load;k++)glRects(-1,-1,1,1);glUseProgram(0);}glClearColor(.12,.12,.14,1);glClear(GL_COLOR_BUFFER_BIT);
  glEnable(GL_SCISSOR_TEST);glScissor((n*16)%gw,0,32,gh);glClearColor(.75,.75,.75,1);glClear(GL_COLOR_BUFFER_BIT);
  if(vs&&off&&t>off){SDL_GL_SetSwapInterval(0);vs=0;fprintf(stderr,"with vsync: %.1f frames a second\n",n/t);}if(!vs&&!load)SDL_Delay(4);SDL_GL_SwapWindow(w);n++;t=(double)(SDL_GetPerformanceCounter()-t0)/f;}
end: fprintf(stderr,"bar: %dx%d, %.1f frames a second for %.1f s, %s\n",gw,gh,n/t,t,(char*)glGetString(GL_RENDERER));SDL_Quit();return 0;}
