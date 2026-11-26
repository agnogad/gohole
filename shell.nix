{ pkgs ? import <nixpkgs> {} }:

let
  libs = with pkgs; [
    glib
    gtk3
    webkitgtk_4_1
    libsoup_3
    gdk-pixbuf
    pango
    cairo
    atk
    harfbuzz
  ];
in
pkgs.mkShell {
  buildInputs = with pkgs; [
    go
    bun
    yt-dlp
    ffmpeg
  ] ++ libs;

  LD_LIBRARY_PATH = pkgs.lib.makeLibraryPath libs;
  WEBKIT_DISABLE_DMABUF_RENDERER = "1";
  WEBKIT_DISABLE_COMPOSITING_MODE = "1";
  GDK_DPI_SCALE = "1";
}
