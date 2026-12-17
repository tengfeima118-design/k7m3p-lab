package workbuddy

import "encoding/base64"

func base64Raw(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
