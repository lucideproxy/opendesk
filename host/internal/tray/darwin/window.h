#include <stdbool.h>
#include <stdint.h>

void *trayWindowCreate(uintptr_t handle, const char *title, bool main);
void trayWindowFill(void *window, const char *page);
void trayWindowShow(void *window, bool takeFocus);
void trayWindowRelease(void *window);

bool trayHasPicture(const char *name);
char *trayWindowDescribe(void *window);
void trayWindowType(void *window, const char *text);
void trayWindowClick(void *window, const char *button);
void trayWindowFocus(void *window, const char *control);
char *trayWindowFocused(void *window);
