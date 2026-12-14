#include <ncurses.h>
#include <locale.h>
#include <libxml/HTMLparser.h>
#include <libxml/tree.h>
#include <string.h>
static inline void startUI(void){
 setlocale(LC_ALL,""); initscr(); cbreak(); noecho(); keypad(stdscr,1); curs_set(0);
 if(has_colors()){ start_color(); use_default_colors();
 int rich=COLORS>=256;
 init_pair(1,rich?75:COLOR_CYAN,-1);
 init_pair(2,COLOR_WHITE,rich?26:COLOR_BLUE);
 init_pair(3,COLOR_YELLOW,-1);
 init_pair(4,rich?246:COLOR_WHITE,-1);
 init_pair(5,rich?238:COLOR_BLUE,-1);
 init_pair(6,-1,-1);
 init_pair(7,rich?153:COLOR_WHITE,rich?26:COLOR_BLUE);
  }
}
static inline int widthUI(void){return COLS;}
static inline int heightUI(void){return LINES;}
static inline void lineUI(int y,int x,const char *s,int c){
 attrset(COLOR_PAIR(c) | (c==2 && !has_colors() ? A_REVERSE : (c==1 || c==2 || c==6 ? A_BOLD : 0))); mvaddstr(y,x,s); attrset(A_NORMAL);
}
static inline int keyUI(void){
 int c=getch(); switch(c){case KEY_UP:return 'k'; case KEY_DOWN:return 'j';case KEY_RIGHT:return 'l';case KEY_LEFT:return 'h';case KEY_NPAGE:return ' ';case KEY_PPAGE:return 'b';case KEY_ENTER:return 10;case KEY_BACKSPACE:return 127;default:return c;}
}
static inline void walkText(xmlNode *n,xmlBufferPtr buf){
 for(;n;n=n->next){
 if(n->type==XML_TEXT_NODE){xmlBufferCat(buf,n->content);continue;}
 if(n->type!=XML_ELEMENT_NODE) continue;
 const char *t=(const char*)n->name;
 if(!strcmp(t,"script")||!strcmp(t,"style")||!strcmp(t,"head"))continue;
 if(!strcmp(t,"li"))xmlBufferCCat(buf,"\n• ");
 walkText(n->children,buf);
 if(!strcmp(t,"p")||!strcmp(t,"br")||!strcmp(t,"div")||!strcmp(t,"li")||t[0]=='h')xmlBufferCCat(buf,"\n");
 }}
static inline char *renderText(const char *s){
 htmlDocPtr doc=htmlReadMemory(s,strlen(s),NULL,"UTF-8",HTML_PARSE_NONET|HTML_PARSE_NOERROR|HTML_PARSE_NOWARNING|HTML_PARSE_RECOVER);
 if(!doc)return strdup(s);
 xmlBufferPtr buf=xmlBufferCreate();walkText(xmlDocGetRootElement(doc),buf);
 char *r=strdup((const char*)xmlBufferContent(buf));xmlBufferFree(buf);xmlFreeDoc(doc);return r;
}
static inline void waitUI(int ms){wtimeout(stdscr,ms);}
static inline char *firstImage(const char *s){
 htmlDocPtr d=htmlReadMemory(s,strlen(s),NULL,"UTF-8",HTML_PARSE_NONET|HTML_PARSE_NOERROR|HTML_PARSE_NOWARNING|HTML_PARSE_RECOVER);
 if(!d)return NULL;
 xmlNode *n=xmlDocGetRootElement(d);
 char *result=NULL;
 while(n){
  if(n->type==XML_ELEMENT_NODE && !strcmp((char*)n->name,"img")){
   xmlChar *src=xmlGetProp(n,BAD_CAST "src"),*width=xmlGetProp(n,BAD_CAST "width");
   if(src && *src && (!width || atoi((char*)width)!=1))result=strdup((char*)src);
   xmlFree(src);xmlFree(width);
   if(result)break;
  }
  if(n->children){n=n->children;continue;}
  while(n && !n->next)n=n->parent;
  if(n)n=n->next;
 }
 xmlFreeDoc(d);return result;
}
// Only read metadata. Never run publisher JavaScript or load external resources.
static inline char *leadImage(const char *s){
 htmlDocPtr d=htmlReadMemory(s,strlen(s),NULL,"UTF-8",HTML_PARSE_NONET|HTML_PARSE_NOERROR|HTML_PARSE_NOWARNING|HTML_PARSE_RECOVER);
 if(!d)return NULL;
 xmlNode *n=xmlDocGetRootElement(d);
 char *result=NULL;
 while(n){
  if(n->type==XML_ELEMENT_NODE && !strcmp((char*)n->name,"meta")){
   xmlChar *k=xmlGetProp(n,BAD_CAST "property");
   if(!k) k=xmlGetProp(n,BAD_CAST "name");
   if(k && (!strcasecmp((char*)k,"og:image") || !strcasecmp((char*)k,"og:image:secure_url") ||
            !strcasecmp((char*)k,"twitter:image") || !strcasecmp((char*)k,"twitter:image:src"))){
    xmlChar *v=xmlGetProp(n,BAD_CAST "content");
    if(v && *v) result=strdup((char*)v);
    xmlFree(v);
   }
   xmlFree(k);
   if(result)break;
  }
  if(n->children){n=n->children;continue;}
  while(n && !n->next)n=n->parent;
  if(n)n=n->next;
 }
 xmlFreeDoc(d);return result;
}
