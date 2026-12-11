package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-class-backend/config"
	"e-class-backend/models"
)

type kelasInput struct {
	Nama              string `json:"nama"`
	Tingkat           string `json:"tingkat"`
	JurusanID         uint   `json:"jurusan_id"`
	JurusanIDLegacy   uint   `json:"jurusanId"`
	WaliKelasID       *uint  `json:"wali_kelas_id"`
	WaliKelasIDLegacy *uint  `json:"waliKelasId"`
}

func (input kelasInput) jurusanID() uint {
	if input.JurusanID != 0 {
		return input.JurusanID
	}
	return input.JurusanIDLegacy
}

func (input kelasInput) waliKelasID() *uint {
	if input.WaliKelasID != nil {
		return input.WaliKelasID
	}
	return input.WaliKelasIDLegacy
}

func CreateKelas(c *gin.Context) {
	var input kelasInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	kelas := models.Kelas{
		Nama:        input.Nama,
		Tingkat:     input.Tingkat,
		JurusanID:   input.jurusanID(),
		WaliKelasID: input.waliKelasID(),
	}

	if err := config.DB.Create(&kelas).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	config.DB.Preload("Jurusan").First(&kelas, kelas.ID)
	c.JSON(http.StatusCreated, kelas)
}

func ListKelas(c *gin.Context) {
	var kelas []models.Kelas
	query := config.DB.Preload("Jurusan")
	if jurusanID := c.Query("jurusan_id"); jurusanID != "" {
		query = query.Where("jurusan_id = ?", jurusanID)
	}
	if err := query.Order("tingkat, nama").Find(&kelas).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memuat data kelas"})
		return
	}
	response := make([]gin.H, 0, len(kelas))
	for _, item := range kelas {
		var studentCount int64
		if err := config.DB.Model(&models.User{}).Where("role = ? AND kelas_id = ?", "siswa", item.ID).Count(&studentCount).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memuat jumlah siswa"})
			return
		}
		waliNama := ""
		if item.WaliKelasID != nil {
			if err := config.DB.Model(&models.User{}).Select("nama").Where("id = ? AND role = ?", *item.WaliKelasID, "guru").Scan(&waliNama).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memuat wali kelas"})
				return
			}
		}
		response = append(response, gin.H{
			"id": item.ID, "nama": item.Nama, "tingkat": item.Tingkat,
			"jurusan_id": item.JurusanID, "jurusanId": item.JurusanID, "jurusan": item.Jurusan,
			"wali_kelas_id": item.WaliKelasID, "waliKelasId": item.WaliKelasID,
			"wali_kelas_nama": waliNama, "jumlah_siswa": studentCount,
		})
	}
	c.JSON(http.StatusOK, response)
}

func GetKelasByID(c *gin.Context) {
	var kelas models.Kelas
	if err := config.DB.Preload("Jurusan").First(&kelas, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, kelas)
}

func UpdateKelas(c *gin.Context) {
	var kelas models.Kelas
	if err := config.DB.First(&kelas, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Tidak ditemukan"})
		return
	}

	var input kelasInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if input.Nama != "" {
		kelas.Nama = input.Nama
	}
	if input.Tingkat != "" {
		kelas.Tingkat = input.Tingkat
	}
	if jurusanID := input.jurusanID(); jurusanID != 0 {
		kelas.JurusanID = jurusanID
	}
	if waliKelasID := input.waliKelasID(); waliKelasID != nil {
		kelas.WaliKelasID = waliKelasID
	}
	if err := config.DB.Save(&kelas).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memperbarui kelas"})
		return
	}
	config.DB.Preload("Jurusan").First(&kelas, kelas.ID)
	c.JSON(http.StatusOK, kelas)
}

func DeleteKelas(c *gin.Context) {
	if err := config.DB.Delete(&models.Kelas{}, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Berhasil dihapus"})
}
