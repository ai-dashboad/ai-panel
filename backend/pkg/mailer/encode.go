package mailer

import "mime"

func mimeQ(s string) string { return mime.BEncoding.Encode("UTF-8", s) }
