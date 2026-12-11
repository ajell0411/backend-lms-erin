package handlers

import (
    "net/http"

    "github.com/gin-gonic/gin"

    "e-class-backend/models"
)

// Asesmen yang sudah dipublish tidak boleh diubah atau dihapus.
func guruTolakPublished(c *gin.Context, k models.Kuis) bool {
    if guruStatusPublikasi(k.Status) != "published" || len(guruBacaSoal(k.Soal)) == 0 {
        return false
    }
    guruPortalGagal(c, http.StatusConflict, "Asesmen sudah dipublikasikan, tidak bisa diubah atau dihapus")
    return true
}
