package gtk

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

func currentThread() int { return syscall.Gettid() }

// Compare every binding with declarations from the installed development
// headers. Optional on machines lacking headers; the audition host must record
// PASS rather than SKIP. This compiles no C and calls no native functions.
func TestBindingsMatchHeaders(t *testing.T) {
	paths := []string{
		"/usr/include/gtk-3.0/gtk/gtkmain.h", "/usr/include/gtk-3.0/gtk/gtkwindow.h", "/usr/include/gtk-3.0/gtk/gtkwidget.h",
		"/usr/include/glib-2.0/glib/gmain.h", "/usr/include/glib-2.0/gobject/gsignal.h", "/usr/include/glib-2.0/gobject/gobject.h",
		"/usr/include/gtk-3.0/gtk/gtkdrawingarea.h", "/usr/include/gtk-3.0/gtk/gtkcontainer.h", "/usr/include/gtk-3.0/gdk/gdkwindow.h",
		"/usr/include/gtk-3.0/gdk/gdkevents.h", "/usr/include/gtk-3.0/gdk/gdkkeys.h", "/usr/include/gtk-3.0/gdk/gdkdisplay.h",
		"/usr/include/gtk-3.0/gdk/gdkcursor.h", "/usr/include/gtk-3.0/gdk/gdkdevice.h", "/usr/include/gtk-3.0/gdk/gdkseat.h",
		"/usr/include/cairo/cairo.h", "/usr/include/gtk-3.0/gtk/gtkimcontext.h", "/usr/include/gtk-3.0/gtk/gtkimmulticontext.h",
		"/usr/include/gtk-3.0/gtk/gtkclipboard.h", "/usr/include/gtk-3.0/gtk/gtkselection.h", "/usr/include/gtk-3.0/gdk/gdkproperty.h",
		"/usr/include/glib-2.0/glib/gmem.h",
	}
	var corpus strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			t.Skip("native development headers absent:", path)
		}
		if err != nil {
			t.Fatal(err)
		}
		corpus.Write(data)
	}
	bindings := map[string]any{
		"gtk_init_check": n.initCheck, "gtk_window_new": n.windowNew, "gtk_window_set_title": n.setTitle,
		"gtk_window_set_default_size": n.setDefaultSize,
		"gtk_widget_show_all":         n.show, "gtk_widget_destroy": n.destroy, "gtk_widget_get_scale_factor": n.getScale,
		"g_signal_connect_data": n.connect, "g_signal_handler_disconnect": n.disconnect,
		"g_object_ref": n.ref, "g_object_unref": n.unref, "g_main_context_default": n.defaultContext,
		"g_main_context_acquire": n.acquire, "g_main_context_release": n.release, "g_main_context_iteration": n.iteration,
		"g_idle_add_full": n.idleAdd, "g_source_remove": n.removeSource,
		"gtk_drawing_area_new": n.drawingAreaNew, "gtk_container_add": n.containerAdd,
		"gtk_widget_queue_draw": n.queueDraw, "gtk_widget_get_allocated_width": n.allocatedWidth,
		"gtk_widget_get_allocated_height": n.allocatedHeight, "gtk_widget_get_mapped": n.mapped,
		"gtk_widget_get_window": n.widgetWindow, "gdk_window_get_state": n.windowState,
		"cairo_image_surface_create": n.imageSurfaceCreate, "cairo_image_surface_get_data": n.imageSurfaceData,
		"cairo_image_surface_get_stride": n.imageSurfaceStride, "cairo_surface_status": n.surfaceStatus,
		"cairo_surface_flush": n.surfaceFlush, "cairo_surface_mark_dirty": n.surfaceMarkDirty,
		"cairo_surface_set_device_scale": n.surfaceSetScale, "cairo_surface_destroy": n.surfaceDestroy,
		"cairo_set_source_surface": n.setSourceSurface, "cairo_paint": n.paint,
		"cairo_status":      n.contextStatus,
		"gtk_window_resize": n.windowResize, "gtk_window_iconify": n.windowIconify,
		"gtk_window_deiconify": n.windowDeiconify, "gtk_window_present": n.windowPresent, "cairo_surface_write_to_png": n.surfaceWritePNG,
		"gtk_widget_add_events": n.addEvents, "gtk_widget_set_can_focus": n.setCanFocus, "gtk_widget_grab_focus": n.grabFocus,
		"gdk_event_get_event_type": n.eventType, "gdk_event_get_coords": n.eventCoords, "gdk_event_get_button": n.eventButton,
		"gdk_event_get_keyval": n.eventKeyval, "gdk_event_get_state": n.eventState,
		"gdk_event_get_scroll_direction": n.eventScrollDirection, "gdk_event_get_scroll_deltas": n.eventScrollDeltas,
		"gdk_event_get_pointer_emulated": n.eventEmulated,
		"gdk_event_get_keycode":          n.eventKeycode, "gdk_display_get_default": n.displayDefault,
		"gdk_keymap_get_for_display": n.keymapFor, "gdk_keymap_translate_keyboard_state": n.translateKey,
		"gdk_window_get_events": n.windowEvents, "gdk_window_set_events": n.windowSetEvents,
		"gdk_cursor_new_from_name": n.cursorNew, "gdk_window_set_cursor": n.windowSetCursor,
		"gdk_display_get_default_seat": n.defaultSeat, "gdk_seat_get_pointer": n.seatPointer,
		"gdk_window_get_device_position": n.devicePosition, "gdk_device_get_window_at_position_double": n.windowAtPointer,
		"gtk_im_multicontext_new": n.imNew, "gtk_im_context_set_client_window": n.imClientWindow,
		"gtk_im_context_focus_in": n.imFocusIn, "gtk_im_context_focus_out": n.imFocusOut, "gtk_im_context_reset": n.imReset,
		"gtk_im_context_set_use_preedit": n.imUsePreedit, "gtk_im_context_set_cursor_location": n.imCursorLocation,
		"gtk_im_context_filter_keypress": n.imFilter, "gtk_im_context_get_preedit_string": n.imPreedit,
		"gdk_keyval_to_unicode": n.keyvalUnicode, "gdk_event_get_time": n.eventTime, "g_free": n.free,
		"gdk_atom_intern": n.atom, "gtk_clipboard_get": n.clipboardGet, "gtk_clipboard_request_text": n.clipboardRequest,
		"gtk_clipboard_set_with_data": n.clipboardSet, "gtk_target_list_new": n.targetListNew,
		"gtk_target_list_add_text_targets": n.targetListAddText, "gtk_target_list_unref": n.targetListUnref,
		"gtk_target_table_new_from_list": n.targetTable, "gtk_target_table_free": n.targetTableFree,
		"gtk_selection_data_set_text": n.selectionSetText,
	}
	stripName := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*\s*$`)
	for name, binding := range bindings {
		pattern := regexp.MustCompile(`(?s)([A-Za-z_][A-Za-z0-9_]*\s*\*?)\s*\(?` + name + `\)?\s*\(([^();]*)\)\s*(?:G_GNUC_CONST\s*)?;`)
		match := pattern.FindStringSubmatch(corpus.String())
		if match == nil {
			t.Errorf("declaration not found: %s", name)
			continue
		}
		typ := reflect.TypeOf(binding)
		if strings.TrimSpace(match[1]) == "void" {
			if typ.NumOut() != 0 {
				t.Errorf("%s: void return bound as %v", name, typ)
			}
		} else if typ.NumOut() != 1 || !matchesC(match[1], typ.Out(0).Kind()) {
			t.Errorf("%s: return %s bound as %v", name, match[1], typ)
		}
		parameters := strings.Split(match[2], ",")
		if strings.TrimSpace(match[2]) == "void" {
			parameters = nil
		}
		if typ.NumIn() != len(parameters) {
			t.Errorf("%s: parameter count: header %d Go %d", name, len(parameters), typ.NumIn())
			continue
		}
		for i, parameter := range parameters {
			ctype := strings.TrimSpace(stripName.ReplaceAllString(parameter, ""))
			if !matchesC(ctype, typ.In(i).Kind()) {
				t.Errorf("%s parameter %d: %s bound as %v", name, i, ctype, typ.In(i))
			}
		}
	}
}

func matchesC(ctype string, kind reflect.Kind) bool {
	ctype = strings.Join(strings.Fields(ctype), " ")
	if strings.Contains(ctype, "*") {
		return kind == reflect.Uintptr || kind == reflect.UnsafePointer || kind == reflect.Pointer ||
			(kind == reflect.String && (strings.Contains(ctype, "char") || strings.Contains(ctype, "gchar")))
	}
	switch ctype {
	case "int", "gint", "gboolean", "GtkWindowType", "GConnectFlags", "cairo_format_t", "cairo_status_t", "GdkEventType", "GdkEventMask":
		return kind == reflect.Int32
	case "guint", "guint32", "GdkWindowState", "GdkModifierType":
		return kind == reflect.Uint32
	case "double":
		return kind == reflect.Float64
	case "gulong":
		return kind == reflect.Uint64
	case "gpointer", "GCallback", "GSourceFunc", "GDestroyNotify", "GClosureNotify",
		"GdkAtom", "GtkClipboardTextReceivedFunc", "GtkClipboardGetFunc", "GtkClipboardClearFunc":
		return kind == reflect.Uintptr
	}
	return false
}
