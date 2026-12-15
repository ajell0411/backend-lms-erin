package handlers

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"e-class-backend/config"
	"e-class-backend/models"
)

const (
	imporMaxBaris  = 500
	imporMaxUkuran = 2 << 20
)

type imporKesalahan struct {
	Baris    int    `json:"baris"`
	Username string `json:"username"`
	Alasan   string `json:"alasan"`
}

type imporHasil struct {
	Total     int              `json:"total"`
	Berhasil  int              `json:"berhasil"`
	Gagal     int              `json:"gagal"`
	Kesalahan []imporKesalahan `json:"kesalahan"`
}

func imporGagal(c *gin.Context, status int, pesan string) {
	c.JSON(status, gin.H{"success": false, "error": pesan, "message": pesan})
}

func imporNorm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, x := range []string{" ", "_", "*", "-", "/", "."} {
		s = strings.ReplaceAll(s, x, "")
	}
	return s
}

func imporKolom(idx map[string]int, nama ...string) int {
	for _, n := range nama {
		if i, ok := idx[imporNorm(n)]; ok {
			return i
		}
	}
	return -1
}

func imporSel(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func imporBarisKosong(row []string) bool {
	for _, v := range row {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

// imporBaca membaca berkas xlsx dari form field "file". Mengembalikan baris data (tanpa header) dan peta header.
func imporBaca(c *gin.Context) ([][]string, map[string]int, bool) {
	fh, err := c.FormFile("file")
	if err != nil {
		imporGagal(c, http.StatusBadRequest, "Berkas Excel wajib dipilih")
		return nil, nil, false
	}
	if strings.ToLower(filepath.Ext(fh.Filename)) != ".xlsx" {
		imporGagal(c, http.StatusBadRequest, "Hanya berkas .xlsx yang diterima")
		return nil, nil, false
	}
	if fh.Size > imporMaxUkuran {
		imporGagal(c, http.StatusBadRequest, "Ukuran berkas maksimal 2 MB")
		return nil, nil, false
	}
	src, err := fh.Open()
	if err != nil {
		imporGagal(c, http.StatusBadRequest, "Berkas tidak bisa dibuka")
		return nil, nil, false
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, imporMaxUkuran+1))
	if err != nil {
		imporGagal(c, http.StatusBadRequest, "Berkas tidak bisa dibaca")
		return nil, nil, false
	}
	f, err := excelize.OpenReader(strings.NewReader(string(data)))
	if err != nil {
		imporGagal(c, http.StatusBadRequest, "Berkas bukan file Excel (.xlsx) yang valid")
		return nil, nil, false
	}
	defer f.Close()
	sheet := "Data"
	if idx, _ := f.GetSheetIndex(sheet); idx < 0 {
		sheet = f.GetSheetName(0)
	}
	rows, err := f.GetRows(sheet)
	if err != nil || len(rows) == 0 {
		imporGagal(c, http.StatusBadRequest, "Berkas kosong")
		return nil, nil, false
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		if k := imporNorm(h); k != "" {
			if _, ada := idx[k]; !ada {
				idx[k] = i
			}
		}
	}
	data2 := rows[1:]
	if len(data2) > imporMaxBaris {
		imporGagal(c, http.StatusBadRequest, fmt.Sprintf("Maksimal %d baris data per berkas", imporMaxBaris))
		return nil, nil, false
	}
	return data2, idx, true
}

func imporPasswordDefault(bawaan string) string {
	if v := strings.TrimSpace(os.Getenv("IMPOR_PASSWORD_DEFAULT")); v != "" {
		return v
	}
	return bawaan
}

func imporHimpun(kolom string, tabel string) map[string]bool {
	var daftar []string
	config.DB.Raw("SELECT " + kolom + " FROM " + tabel + " WHERE " + kolom + " IS NOT NULL").Scan(&daftar)
	out := map[string]bool{}
	for _, v := range daftar {
		out[strings.ToLower(strings.TrimSpace(v))] = true
	}
	return out
}

func imporTemplate(c *gin.Context, namaBerkas string, header []string, contoh [][]string, petunjuk []string) {
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Data")
	teks, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	if kol, err := excelize.ColumnNumberToName(len(header)); err == nil {
		_ = f.SetColStyle("Data", "A:"+kol, teks)
	}
	h := make([]interface{}, len(header))
	for i, v := range header {
		h[i] = v
	}
	_ = f.SetSheetRow("Data", "A1", &h)
	for r, baris := range contoh {
		b := make([]interface{}, len(baris))
		for i, v := range baris {
			b[i] = v
		}
		cell, _ := excelize.CoordinatesToCellName(1, r+2)
		_ = f.SetSheetRow("Data", cell, &b)
	}
	f.NewSheet("Petunjuk")
	for i, t := range petunjuk {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetCellValue("Petunjuk", cell, t)
	}
	_ = f.SetColWidth("Petunjuk", "A", "A", 100)
	buf, err := f.WriteToBuffer()
	if err != nil {
		imporGagal(c, http.StatusInternalServerError, "Gagal membuat template")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+namaBerkas+`"`)
	if c.Query("json") == "1" {
		c.JSON(http.StatusOK, gin.H{"nama": namaBerkas, "base64": base64.StdEncoding.EncodeToString(buf.Bytes())})
		return
	}
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

func TemplateImporSiswa(c *gin.Context) {
	imporTemplate(c, "template-siswa.xlsx",
		[]string{"Nama*", "Username*", "Password", "NISN", "Email", "Jenis Kelamin", "Telepon"},
		[][]string{{"Budi Santoso", "budi.santoso", "", "0012345678", "", "Laki-laki", "081234567890"}},
		[]string{
			"PETUNJUK PENGISIAN (SISWA)",
			"Kolom bertanda * wajib diisi: Nama dan Username.",
			"Kelas tidak ada di berkas ini, kelas dipilih di layar sebelum mengunggah.",
			"Username minimal 3 karakter, tanpa spasi, dan tidak boleh sama dengan akun lain.",
			"Password kosong = memakai password default. Jika diisi, minimal 8 karakter.",
			"Email kosong = dibuat otomatis dari username. NISN boleh kosong, tetapi tidak boleh sama dengan siswa lain.",
			"Hapus baris contoh sebelum mengunggah. Maksimal 500 baris, format .xlsx.",
		})
}

func imporKirimTemplate(c *gin.Context, f *excelize.File, namaBerkas string) {
	buf, err := f.WriteToBuffer()
	if err != nil {
		imporGagal(c, http.StatusInternalServerError, "Gagal membuat template")
		return
	}
	c.Header("Content-Disposition", "attachment; filename=\""+namaBerkas+"\"")
	if c.Query("json") == "1" {
		c.JSON(http.StatusOK, gin.H{"nama": namaBerkas, "base64": base64.StdEncoding.EncodeToString(buf.Bytes())})
		return
	}
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

func TemplateImporGuru(c *gin.Context) {
	var daftarKelas []models.Kelas
	config.DB.Order("nama").Find(&daftarKelas)

	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Data")
	teks, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	_ = f.SetColStyle("Data", "A:G", teks)

	header := []interface{}{"Nama*", "Username*", "Kelas", "Email", "Password", "NIP", "Telepon"}
	_ = f.SetSheetRow("Data", "A1", &header)

	contoh1, contoh2 := "", ""
	if len(daftarKelas) > 0 {
		contoh1 = daftarKelas[0].Nama
	}
	if len(daftarKelas) > 1 {
		contoh2 = daftarKelas[1].Nama
	}
	baris1 := []interface{}{"Siti Aminah", "siti.aminah", contoh1, "", "", "", "081234567890"}
	_ = f.SetSheetRow("Data", "A2", &baris1)
	if contoh2 != "" {
		baris2 := []interface{}{"Siti Aminah", "siti.aminah", contoh2, "", "", "", ""}
		_ = f.SetSheetRow("Data", "A3", &baris2)
	}
	_ = f.SetColWidth("Data", "A", "B", 24)
	_ = f.SetColWidth("Data", "C", "C", 20)
	_ = f.SetColWidth("Data", "D", "G", 22)

	petunjuk := []string{
		"PETUNJUK PENGISIAN (GURU)",
		"Kolom bertanda * wajib diisi: Nama dan Username.",
		"Pelajaran dipilih di layar sebelum mengunggah. Semua guru di berkas ini mendapat pelajaran yang dipilih.",
		"Kelas dipilih dari dropdown dan harus sudah ada di sistem. Kelas boleh dikosongkan.",
		"Guru yang mengajar beberapa kelas: tulis beberapa baris dengan username dan nama yang sama.",
		"Username minimal 3 karakter, tanpa spasi, dan tidak boleh sama dengan akun lain.",
		"Password kosong = memakai password default. Jika diisi, minimal 8 karakter.",
		"Email kosong = dibuat otomatis dari username.",
		"Hapus baris contoh sebelum mengunggah. Maksimal 500 baris, format .xlsx.",
	}
	f.NewSheet("Petunjuk")
	for i, t := range petunjuk {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetCellValue("Petunjuk", cell, t)
	}
	_ = f.SetColWidth("Petunjuk", "A", "A", 100)

	f.NewSheet("Daftar")
	for i, k := range daftarKelas {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetCellValue("Daftar", cell, k.Nama)
	}
	if len(daftarKelas) > 0 {
		dv := excelize.NewDataValidation(true)
		dv.Sqref = "C2:C501"
		dv.SetSqrefDropList("Daftar!$A$1:$A$" + strconv.Itoa(len(daftarKelas)))
		dv.SetError(excelize.DataValidationErrorStyleWarning, "Kelas tidak ada di daftar", "Pilih kelas dari dropdown. Kelas yang tidak ada di sistem akan ditolak saat impor.")
		_ = f.AddDataValidation("Data", dv)
	}
	_ = f.SetSheetVisible("Daftar", false)

	imporKirimTemplate(c, f, "template-guru.xlsx")
}

func ImporGuru(c *gin.Context) {
	pelID, err := strconv.Atoi(strings.TrimSpace(c.PostForm("pelajaran_id")))
	var pelajaran models.Pelajaran
	if err != nil || pelID <= 0 || config.DB.First(&pelajaran, pelID).Error != nil {
		imporGagal(c, http.StatusBadRequest, "Pelajaran wajib dipilih")
		return
	}
	rows, idx, ok := imporBaca(c)
	if !ok {
		return
	}
	cNama, cUser := imporKolom(idx, "nama", "namalengkap"), imporKolom(idx, "username")
	if cNama < 0 || cUser < 0 {
		imporGagal(c, http.StatusBadRequest, "Kolom wajib tidak ditemukan: Nama dan Username")
		return
	}
	cKelas, cEmail, cPass := imporKolom(idx, "kelas"), imporKolom(idx, "email"), imporKolom(idx, "password", "katasandi")
	cNip, cTelp := imporKolom(idx, "nip"), imporKolom(idx, "telepon", "nohp")

	var daftarKelas []models.Kelas
	config.DB.Find(&daftarKelas)
	kelasMap := map[string]models.Kelas{}
	for _, k := range daftarKelas {
		key := strings.ToLower(strings.TrimSpace(k.Nama))
		if _, ada := kelasMap[key]; !ada {
			kelasMap[key] = k
		}
	}

	userAda := imporHimpun("username", "users")
	emailAda := imporHimpun("email", "users")
	bawaan := imporPasswordDefault("guru12345")

	type guruBaru struct {
		user  models.User
		kelas []models.Kelas
		baris int
	}
	var hasil imporHasil
	var baru []guruBaru
	posisi := map[string]int{}
	diterima := 0
	for i, row := range rows {
		if imporBarisKosong(row) {
			continue
		}
		hasil.Total++
		baris := i + 2
		nama, username := imporSel(row, cNama), imporSel(row, cUser)
		salah := func(alasan string) {
			hasil.Gagal++
			hasil.Kesalahan = append(hasil.Kesalahan, imporKesalahan{Baris: baris, Username: username, Alasan: alasan})
		}
		if nama == "" || username == "" {
			salah("Nama dan username wajib diisi")
			continue
		}
		var kls []models.Kelas
		kelasOk := true
		for _, n := range imporPisah(imporSel(row, cKelas)) {
			k, ada := kelasMap[strings.ToLower(n)]
			if !ada {
				salah("Kelas tidak ditemukan: " + n)
				kelasOk = false
				break
			}
			kls = append(kls, k)
		}
		if !kelasOk {
			continue
		}
		if pos, ada := posisi[strings.ToLower(username)]; ada {
			if !strings.EqualFold(baru[pos].user.Nama, nama) {
				salah(fmt.Sprintf("Nama berbeda dari baris %d yang memakai username yang sama", baru[pos].baris))
				continue
			}
			for _, k := range kls {
				sudah := false
				for _, e := range baru[pos].kelas {
					if e.ID == k.ID {
						sudah = true
						break
					}
				}
				if !sudah {
					baru[pos].kelas = append(baru[pos].kelas, k)
				}
			}
			diterima++
			continue
		}
		password := imporSel(row, cPass)
		if m := imporValidasiDasar(username, password); m != "" {
			salah(m)
			continue
		}
		if userAda[strings.ToLower(username)] {
			salah("Username sudah dipakai")
			continue
		}
		email := imporSel(row, cEmail)
		if email == "" {
			email = username + "@eclass.local"
		}
		if emailAda[strings.ToLower(email)] {
			salah("Email sudah dipakai")
			continue
		}
		if password == "" {
			password = bawaan
		}
		hash, errHash := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if errHash != nil {
			salah("Gagal memproses password")
			continue
		}
		uname := username
		u := models.User{
			Nama: nama, Username: &uname, Email: email, Password: string(hash), Role: "guru", Status: "aktif",
			NIP: imporSel(row, cNip), Telepon: imporSel(row, cTelp),
		}
		userAda[strings.ToLower(username)] = true
		emailAda[strings.ToLower(email)] = true
		posisi[strings.ToLower(username)] = len(baru)
		baru = append(baru, guruBaru{user: u, kelas: kls, baris: baris})
		diterima++
	}

	if errTx := config.DB.Transaction(func(tx *gorm.DB) error {
		for i := range baru {
			g := &baru[i]
			if e := tx.Create(&g.user).Error; e != nil {
				return fmt.Errorf("baris %d: %w", g.baris, e)
			}
			if e := tx.Model(&g.user).Association("Pelajaran").Append([]models.Pelajaran{pelajaran}); e != nil {
				return fmt.Errorf("baris %d: %w", g.baris, e)
			}
			for _, k := range g.kelas {
				if e := tx.Exec("INSERT OR IGNORE INTO guru_kelas (guru_id, kelas_id, pelajaran_id, created_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP)",
					g.user.ID, k.ID, pelajaran.ID).Error; e != nil {
					return fmt.Errorf("baris %d: %w", g.baris, e)
				}
			}
		}
		return nil
	}); errTx != nil {
		imporGagal(c, http.StatusInternalServerError, "Impor dibatalkan, tidak ada data yang disimpan: "+errTx.Error())
		return
	}
	hasil.Berhasil = diterima
	if len(baru) > 0 {
		recordAktivitas(c, "mengimpor", "guru", fmt.Sprintf("%d guru (%s)", len(baru), pelajaran.Nama))
	}
	imporSelesai(c, hasil)
}

func imporSelesai(c *gin.Context, hasil imporHasil) {
	if hasil.Kesalahan == nil {
		hasil.Kesalahan = []imporKesalahan{}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": hasil})
}

func imporValidasiDasar(username, password string) string {
	if len(username) < 3 {
		return "Username minimal 3 karakter"
	}
	if strings.ContainsAny(username, " \t") {
		return "Username tidak boleh mengandung spasi"
	}
	if password != "" && len(password) < 8 {
		return "Password minimal 8 karakter"
	}
	return ""
}

func ImporSiswa(c *gin.Context) {
	kelasID, err := strconv.Atoi(strings.TrimSpace(c.PostForm("kelas_id")))
	var kelas models.Kelas
	if err != nil || kelasID <= 0 || config.DB.First(&kelas, kelasID).Error != nil {
		imporGagal(c, http.StatusBadRequest, "Kelas wajib dipilih")
		return
	}
	rows, idx, ok := imporBaca(c)
	if !ok {
		return
	}
	cNama, cUser := imporKolom(idx, "nama", "namalengkap"), imporKolom(idx, "username")
	if cNama < 0 || cUser < 0 {
		imporGagal(c, http.StatusBadRequest, "Kolom wajib tidak ditemukan: Nama dan Username")
		return
	}
	cPass, cNisn := imporKolom(idx, "password", "katasandi"), imporKolom(idx, "nisn", "nisnis", "nis")
	cEmail, cJk, cTelp := imporKolom(idx, "email"), imporKolom(idx, "jeniskelamin"), imporKolom(idx, "telepon", "nohp")

	userAda := imporHimpun("username", "users")
	emailAda := imporHimpun("email", "users")
	nisnAda := imporHimpun("nisn", "users")
	bawaan := imporPasswordDefault("siswa123")
	kelasIDu := uint(kelasID)

	var hasil imporHasil
	var baru []models.User
	var nomor []int
	for i, row := range rows {
		if imporBarisKosong(row) {
			continue
		}
		hasil.Total++
		baris := i + 2
		nama, username := imporSel(row, cNama), imporSel(row, cUser)
		salah := func(alasan string) {
			hasil.Gagal++
			hasil.Kesalahan = append(hasil.Kesalahan, imporKesalahan{Baris: baris, Username: username, Alasan: alasan})
		}
		password := imporSel(row, cPass)
		if nama == "" || username == "" {
			salah("Nama dan username wajib diisi")
			continue
		}
		if m := imporValidasiDasar(username, password); m != "" {
			salah(m)
			continue
		}
		if userAda[strings.ToLower(username)] {
			salah("Username sudah dipakai")
			continue
		}
		email := imporSel(row, cEmail)
		if email == "" {
			email = username + "@eclass.local"
		}
		if emailAda[strings.ToLower(email)] {
			salah("Email sudah dipakai")
			continue
		}
		u := models.User{
			Nama: nama, Email: email, Role: "siswa", Status: "aktif", KelasID: &kelasIDu,
			JenisKelamin: imporSel(row, cJk), Telepon: imporSel(row, cTelp),
		}
		uname := username
		u.Username = &uname
		if nisn := imporSel(row, cNisn); nisn != "" {
			if nisnAda[strings.ToLower(nisn)] {
				salah("NISN sudah dipakai")
				continue
			}
			nisnAda[strings.ToLower(nisn)] = true
			u.NISN = &nisn
		}
		if password == "" {
			password = bawaan
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			salah("Gagal memproses password")
			continue
		}
		u.Password = string(hash)
		userAda[strings.ToLower(username)] = true
		emailAda[strings.ToLower(email)] = true
		baru = append(baru, u)
		nomor = append(nomor, baris)
	}

	if err := config.DB.Transaction(func(tx *gorm.DB) error {
		for i := range baru {
			if err := tx.Create(&baru[i]).Error; err != nil {
				return fmt.Errorf("baris %d: %w", nomor[i], err)
			}
		}
		return nil
	}); err != nil {
		imporGagal(c, http.StatusInternalServerError, "Impor dibatalkan, tidak ada data yang disimpan: "+err.Error())
		return
	}
	hasil.Berhasil = len(baru)
	if hasil.Berhasil > 0 {
		recordAktivitas(c, "mengimpor", "siswa", fmt.Sprintf("%d siswa ke kelas %s", hasil.Berhasil, kelas.Nama))
	}
	imporSelesai(c, hasil)
}

func imporPisah(s string) []string {
	s = strings.NewReplacer(";", ",", "\n", ",").Replace(s)
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
