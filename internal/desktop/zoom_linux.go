//go:build linux && webkit2_41

package desktop

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>

// Wails v2 does not expose the WebView, so we find it in the widget tree of
// our toplevel windows. GTK is not thread-safe: the work runs on the GTK
// main loop through g_idle_add.

static WebKitWebView *gos_find_webview(GtkWidget *w) {
    if (WEBKIT_IS_WEB_VIEW(w)) return WEBKIT_WEB_VIEW(w);
    if (!GTK_IS_CONTAINER(w)) return NULL;
    WebKitWebView *found = NULL;
    GList *children = gtk_container_get_children(GTK_CONTAINER(w));
    for (GList *l = children; l != NULL && found == NULL; l = l->next) {
        found = gos_find_webview(GTK_WIDGET(l->data));
    }
    g_list_free(children);
    return found;
}

static gboolean gos_set_zoom_idle(gpointer data) {
    double level = *(double *)data;
    free(data);
    GList *wins = gtk_window_list_toplevels();
    for (GList *l = wins; l != NULL; l = l->next) {
        WebKitWebView *wv = gos_find_webview(GTK_WIDGET(l->data));
        if (wv != NULL) {
            // Zoom the whole page (layout and images), not only the text.
            webkit_settings_set_zoom_text_only(webkit_web_view_get_settings(wv), FALSE);
            webkit_web_view_set_zoom_level(wv, level);
        }
    }
    g_list_free(wins);
    return G_SOURCE_REMOVE;
}

static void gos_set_zoom(double level) {
    double *p = malloc(sizeof(double));
    *p = level;
    g_idle_add(gos_set_zoom_idle, p);
}
*/
import "C"

// nativeZoom sets WebKitGTK's page zoom, the same mechanism as Ctrl+ in a
// browser: the page lays out at a smaller CSS viewport and everything,
// including Monaco, keeps correct mouse coordinates.
func nativeZoom(level float64) bool {
	C.gos_set_zoom(C.double(level))
	return true
}
