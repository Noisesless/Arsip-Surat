package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"arsip-surat/internal/model"
	"github.com/xuri/excelize/v2"
)

var standardCitizenHeaders = []struct {
	Key   string
	Label string
}{
	{"nik", "NIK"},
	{"no_kk", "No KK"},
	{"full_name", "Nama Lengkap"},
	{"gender", "Jenis Kelamin"},
	{"birth_place", "Tempat Lahir"},
	{"birth_date", "Tanggal Lahir"},
	{"religion", "Agama"},
	{"marital_status", "Status Kawin"},
	{"education", "Pendidikan"},
	{"occupation", "Pekerjaan"},
	{"blood_type", "Golongan Darah"},
	{"citizenship", "Kewarganegaraan"},
	{"address", "Alamat"},
	{"rt", "RT"},
	{"rw", "RW"},
	{"hamlet", "Dusun"},
	{"father_name", "Nama Ayah"},
	{"mother_name", "Nama Ibu"},
	{"residence_status", "Status Penduduk"},
}

func (s *Server) listCitizenFields() []model.CitizenField {
	rows, err := s.db.Query(`SELECT id, field_key, label, field_type, options, required, is_system, sort_order FROM citizen_fields ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var fields []model.CitizenField
	for rows.Next() {
		var f model.CitizenField
		var req, sys int
		if err := rows.Scan(&f.ID, &f.FieldKey, &f.Label, &f.FieldType, &f.Options, &req, &sys, &f.SortOrder); err == nil {
			f.Required = req == 1
			f.IsSystem = sys == 1
			fields = append(fields, f)
		}
	}
	return fields
}

func (s *Server) handleCitizensList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	hamlet := strings.TrimSpace(r.URL.Query().Get("dusun"))
	page := queryInt(r, "page", 1)
	perPage := 25
	offset := (page - 1) * perPage

	where := []string{"1=1"}
	args := []interface{}{}
	if q != "" {
		like := "%" + q + "%"
		where = append(where, "(nik LIKE ? OR no_kk LIKE ? OR full_name LIKE ? OR address LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if hamlet != "" {
		where = append(where, "hamlet = ?")
		args = append(args, hamlet)
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM citizens WHERE `+whereSQL, args...).Scan(&total)

	queryArgs := append(append([]interface{}{}, args...), perPage, offset)
	rows, err := s.db.Query(
		`SELECT id, nik, no_kk, full_name, gender, birth_place, birth_date, religion, marital_status,
		        education, occupation, blood_type, citizenship, address, rt, rw, hamlet,
		        father_name, mother_name, residence_status, custom_data, created_at, updated_at
		   FROM citizens
		  WHERE `+whereSQL+`
		  ORDER BY full_name ASC
		  LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	var citizens []model.Citizen
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var c model.Citizen
			var customJSON string
			if err := rows.Scan(
				&c.ID, &c.NIK, &c.NoKK, &c.FullName, &c.Gender, &c.BirthPlace, &c.BirthDate,
				&c.Religion, &c.MaritalStatus, &c.Education, &c.Occupation, &c.BloodType, &c.Citizenship,
				&c.Address, &c.RT, &c.RW, &c.Hamlet, &c.FatherName, &c.MotherName, &c.ResidenceStatus,
				&customJSON, &c.CreatedAt, &c.UpdatedAt,
			); err == nil {
				c.CustomData = map[string]string{}
				_ = json.Unmarshal([]byte(customJSON), &c.CustomData)
				citizens = append(citizens, c)
			}
		}
	}

	var hamlets []string
	if hRows, err := s.db.Query(`SELECT DISTINCT hamlet FROM citizens WHERE hamlet != '' ORDER BY hamlet ASC`); err == nil {
		defer hRows.Close()
		for hRows.Next() {
			var h string
			if err := hRows.Scan(&h); err == nil {
				hamlets = append(hamlets, h)
			}
		}
	}

	totalPages := (total + perPage - 1) / perPage
	if totalPages < 1 {
		totalPages = 1
	}

	allFields := s.listCitizenFields()
	builtinKK := map[string]bool{
		"nama_kepala_keluarga": true, "alamat_desa": true, "kode_pos": true,
		"kecamatan": true, "kabupaten_kota": true, "provinsi": true,
		"dikeluarkan_tanggal": true, "no_urut_kk": true, "tanggal_perkawinan": true,
		"hubungan_keluarga": true, "no_paspor": true, "no_kitap": true,
		"nik_ayah": true, "tgl_lahir_ayah": true, "nik_ibu": true,
		"tgl_lahir_ibu": true, "nama_berkas_pdf": true,
	}
	var extraFields []model.CitizenField
	for _, f := range allFields {
		if !builtinKK[f.FieldKey] {
			extraFields = append(extraFields, f)
		}
	}

	s.render(w, r, "citizens.html", map[string]interface{}{
		"Title":       "Database Warga",
		"Citizens":    citizens,
		"Fields":      allFields,
		"ExtraFields": extraFields,
		"Hamlets":     hamlets,
		"Query":       q,
		"Hamlet":      hamlet,
		"Total":       total,
		"Page":        page,
		"TotalPages":  totalPages,
	})
}

func (s *Server) handleCitizensSearchAPI(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	like := "%" + q + "%"
	rows, err := s.db.Query(
		`SELECT id, nik, full_name, hamlet, rt, rw, address
		   FROM citizens
		  WHERE nik LIKE ? OR full_name LIKE ?
		  ORDER BY full_name ASC LIMIT 20`,
		like, like,
	)
	type item struct {
		ID      int64  `json:"id"`
		NIK     string `json:"nik"`
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	res := []item{}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var it item
			var hamlet, rt, rw, addr string
			if err := rows.Scan(&it.ID, &it.NIK, &it.Name, &hamlet, &rt, &rw, &addr); err == nil {
				parts := []string{}
				if addr != "" {
					parts = append(parts, addr)
				}
				if rt != "" || rw != "" {
					parts = append(parts, "RT "+rt+"/RW "+rw)
				}
				if hamlet != "" {
					parts = append(parts, hamlet)
				}
				it.Address = strings.Join(parts, ", ")
				res = append(res, it)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleCitizenSave(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	nik := strings.TrimSpace(r.FormValue("nik"))
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	if nik == "" || fullName == "" {
		setFlash(w, "error", "NIK dan Nama Lengkap wajib diisi.")
		http.Redirect(w, r, "/warga", http.StatusSeeOther)
		return
	}

	// Preserve any existing custom keys not present in citizen_fields when updating.
	customMap := make(map[string]string)
	if id > 0 {
		var oldCJ string
		if err := s.db.QueryRow(`SELECT custom_data FROM citizens WHERE id = ?`, id).Scan(&oldCJ); err == nil {
			_ = json.Unmarshal([]byte(oldCJ), &customMap)
		}
	}
	fields := s.listCitizenFields()
	for _, f := range fields {
		val := strings.TrimSpace(r.FormValue("custom_" + f.FieldKey))
		if val != "" {
			customMap[f.FieldKey] = val
		} else {
			delete(customMap, f.FieldKey)
		}
	}
	customBytes, _ := json.Marshal(customMap)

	citizenship := strings.TrimSpace(r.FormValue("citizenship"))
	if citizenship == "" {
		citizenship = "WNI"
	}
	status := strings.TrimSpace(r.FormValue("residence_status"))
	if status == "" {
		status = "Aktif"
	}

	if id == 0 {
		_, err := s.db.Exec(
			`INSERT INTO citizens (
				nik, no_kk, full_name, gender, birth_place, birth_date, religion, marital_status,
				education, occupation, blood_type, citizenship, address, rt, rw, hamlet,
				father_name, mother_name, residence_status, custom_data
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			nik, strings.TrimSpace(r.FormValue("no_kk")), fullName,
			strings.TrimSpace(r.FormValue("gender")), strings.TrimSpace(r.FormValue("birth_place")),
			strings.TrimSpace(r.FormValue("birth_date")), strings.TrimSpace(r.FormValue("religion")),
			strings.TrimSpace(r.FormValue("marital_status")), strings.TrimSpace(r.FormValue("education")),
			strings.TrimSpace(r.FormValue("occupation")), strings.TrimSpace(r.FormValue("blood_type")),
			citizenship, strings.TrimSpace(r.FormValue("address")), strings.TrimSpace(r.FormValue("rt")),
			strings.TrimSpace(r.FormValue("rw")), strings.TrimSpace(r.FormValue("hamlet")),
			strings.TrimSpace(r.FormValue("father_name")), strings.TrimSpace(r.FormValue("mother_name")),
			status, string(customBytes),
		)
		if err != nil {
			setFlash(w, "error", "Gagal menambahkan warga (pastikan NIK belum terdaftar).")
			http.Redirect(w, r, "/warga", http.StatusSeeOther)
			return
		}
		setFlash(w, "success", "Data warga berhasil ditambahkan.")
	} else {
		_, err := s.db.Exec(
			`UPDATE citizens SET
				nik = ?, no_kk = ?, full_name = ?, gender = ?, birth_place = ?, birth_date = ?,
				religion = ?, marital_status = ?, education = ?, occupation = ?, blood_type = ?,
				citizenship = ?, address = ?, rt = ?, rw = ?, hamlet = ?, father_name = ?,
				mother_name = ?, residence_status = ?, custom_data = ?, updated_at = datetime('now','localtime')
			  WHERE id = ?`,
			nik, strings.TrimSpace(r.FormValue("no_kk")), fullName,
			strings.TrimSpace(r.FormValue("gender")), strings.TrimSpace(r.FormValue("birth_place")),
			strings.TrimSpace(r.FormValue("birth_date")), strings.TrimSpace(r.FormValue("religion")),
			strings.TrimSpace(r.FormValue("marital_status")), strings.TrimSpace(r.FormValue("education")),
			strings.TrimSpace(r.FormValue("occupation")), strings.TrimSpace(r.FormValue("blood_type")),
			citizenship, strings.TrimSpace(r.FormValue("address")), strings.TrimSpace(r.FormValue("rt")),
			strings.TrimSpace(r.FormValue("rw")), strings.TrimSpace(r.FormValue("hamlet")),
			strings.TrimSpace(r.FormValue("father_name")), strings.TrimSpace(r.FormValue("mother_name")),
			status, string(customBytes), id,
		)
		if err != nil {
			setFlash(w, "error", "Gagal memperbarui data warga.")
			http.Redirect(w, r, "/warga", http.StatusSeeOther)
			return
		}
		setFlash(w, "success", "Data warga berhasil diperbarui.")
	}
	http.Redirect(w, r, "/warga", http.StatusSeeOther)
}

func (s *Server) handleCitizenDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	_, _ = s.db.Exec(`DELETE FROM citizens WHERE id = ?`, id)
	setFlash(w, "success", "Data warga telah dihapus.")
	http.Redirect(w, r, "/warga", http.StatusSeeOther)
}

func (s *Server) handleCitizenFieldsPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "citizen_fields.html", map[string]interface{}{
		"Title":          "Kelola Kolom Database Warga",
		"StandardFields": standardCitizenHeaders,
		"Fields":         s.listCitizenFields(),
	})
}

func (s *Server) handleCitizenFieldCreate(w http.ResponseWriter, r *http.Request) {
	label := strings.TrimSpace(r.FormValue("label"))
	rawKey := strings.TrimSpace(r.FormValue("field_key"))
	if rawKey == "" {
		rawKey = label
	}
	fieldKey := normalizeFieldKey(rawKey)
	fieldType := strings.TrimSpace(r.FormValue("field_type"))
	options := strings.TrimSpace(r.FormValue("options"))
	required := 0
	if r.FormValue("required") == "1" {
		required = 1
	}

	if label == "" || fieldKey == "" {
		setFlash(w, "error", "Nama label kolom wajib diisi.")
		http.Redirect(w, r, "/warga/fields", http.StatusSeeOther)
		return
	}
	switch fieldType {
	case "text", "number", "date", "select", "textarea":
	default:
		fieldType = "text"
	}

	_, err := s.db.Exec(
		`INSERT INTO citizen_fields (field_key, label, field_type, options, required, is_system, sort_order)
		 VALUES (?, ?, ?, ?, ?, 0, (SELECT COALESCE(MAX(sort_order),0)+10 FROM citizen_fields))`,
		fieldKey, label, fieldType, options, required,
	)
	if err != nil {
		setFlash(w, "error", "Kolom dengan kunci '"+fieldKey+"' sudah ada.")
		http.Redirect(w, r, "/warga/fields", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", "Kolom dinamis '"+label+"' ({{ "+fieldKey+" }}) berhasil ditambahkan.")
	http.Redirect(w, r, "/warga/fields", http.StatusSeeOther)
}

func (s *Server) handleCitizenFieldDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	_, _ = s.db.Exec(`DELETE FROM citizen_fields WHERE id = ? AND is_system = 0`, id)
	setFlash(w, "success", "Kolom dinamis berhasil dihapus.")
	http.Redirect(w, r, "/warga/fields", http.StatusSeeOther)
}

func (s *Server) handleCitizensImportPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "citizens_import.html", map[string]interface{}{
		"Title":          "Import Data Warga (Excel)",
		"StandardFields": standardCitizenHeaders,
		"Fields":         s.listCitizenFields(),
	})
}

func (s *Server) handleCitizensImportSubmit(w http.ResponseWriter, r *http.Request) {
	file, _, err := r.FormFile("excel_file")
	if err != nil {
		setFlash(w, "error", "Pilih file Excel (.xlsx) terlebih dahulu.")
		http.Redirect(w, r, "/warga/import", http.StatusSeeOther)
		return
	}
	defer file.Close()

	xl, err := excelize.OpenReader(file)
	if err != nil {
		setFlash(w, "error", "File Excel tidak dapat dibaca. Pastikan berformat .xlsx.")
		http.Redirect(w, r, "/warga/import", http.StatusSeeOther)
		return
	}
	defer xl.Close()

	sheetName := xl.GetSheetName(0)
	if sheetName == "" {
		setFlash(w, "error", "File Excel tidak memiliki sheet.")
		http.Redirect(w, r, "/warga/import", http.StatusSeeOther)
		return
	}
	rows, err := xl.GetRows(sheetName)
	if err != nil || len(rows) < 2 {
		setFlash(w, "error", "File Excel harus memiliki baris header dan minimal 1 baris data.")
		http.Redirect(w, r, "/warga/import", http.StatusSeeOther)
		return
	}

	headers := make([]string, len(rows[0]))
	for i, h := range rows[0] {
		headers[i] = normalizeHeader(h)
	}

	// Build known custom field lookup.
	customFields := s.listCitizenFields()
	customLookup := map[string]string{}
	for _, f := range customFields {
		customLookup[normalizeHeader(f.FieldKey)] = f.FieldKey
		customLookup[normalizeHeader(f.Label)] = f.FieldKey
	}

	tx, err := s.db.Begin()
	if err != nil {
		setFlash(w, "error", "Gagal memulai transaksi database.")
		http.Redirect(w, r, "/warga/import", http.StatusSeeOther)
		return
	}
	defer tx.Rollback()

	imported, updated, skipped := 0, 0, 0
	for _, row := range rows[1:] {
		if len(row) == 0 {
			continue
		}
		std := map[string]string{}
		custom := map[string]string{}
		for i, cell := range row {
			if i >= len(headers) || headers[i] == "" {
				continue
			}
			val := strings.TrimSpace(cell)
			if val == "" {
				continue
			}
			key := mapStandardHeader(headers[i])
			if key != "" {
				std[key] = val
			} else if ck, ok := customLookup[headers[i]]; ok {
				custom[ck] = val
			} else {
				// Store unknown columns dynamically in custom_data so no Excel data is lost.
				custom[normalizeFieldKey(headers[i])] = val
			}
		}

		nik := std["nik"]
		name := std["full_name"]
		if nik == "" || name == "" {
			skipped++
			continue
		}
		if std["citizenship"] == "" {
			std["citizenship"] = "WNI"
		}
		if std["residence_status"] == "" {
			std["residence_status"] = "Aktif"
		}
		customBytes, _ := json.Marshal(custom)

		var existingID int64
		var existingCustomJSON string
		err := tx.QueryRow(`SELECT id, custom_data FROM citizens WHERE nik = ?`, nik).Scan(&existingID, &existingCustomJSON)
		if err == nil && existingID > 0 {
			// Merge new Excel custom columns into existing custom_data so manual fields (e.g. no_hp) are preserved.
			merged := map[string]string{}
			_ = json.Unmarshal([]byte(existingCustomJSON), &merged)
			for k, v := range custom {
				merged[k] = v
			}
			mergedBytes, _ := json.Marshal(merged)
			_, err = tx.Exec(
				`UPDATE citizens SET
					no_kk = ?, full_name = ?, gender = ?, birth_place = ?, birth_date = ?,
					religion = ?, marital_status = ?, education = ?, occupation = ?, blood_type = ?,
					citizenship = ?, address = ?, rt = ?, rw = ?, hamlet = ?, father_name = ?,
					mother_name = ?, residence_status = ?, custom_data = ?, updated_at = datetime('now','localtime')
				  WHERE id = ?`,
				std["no_kk"], name, std["gender"], std["birth_place"], std["birth_date"],
				std["religion"], std["marital_status"], std["education"], std["occupation"], std["blood_type"],
				std["citizenship"], std["address"], std["rt"], std["rw"], std["hamlet"], std["father_name"],
				std["mother_name"], std["residence_status"], string(mergedBytes), existingID,
			)
			if err == nil {
				updated++
			} else {
				skipped++
			}
		} else {
			_, err = tx.Exec(
				`INSERT INTO citizens (
					nik, no_kk, full_name, gender, birth_place, birth_date, religion, marital_status,
					education, occupation, blood_type, citizenship, address, rt, rw, hamlet,
					father_name, mother_name, residence_status, custom_data
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				nik, std["no_kk"], name, std["gender"], std["birth_place"], std["birth_date"],
				std["religion"], std["marital_status"], std["education"], std["occupation"], std["blood_type"],
				std["citizenship"], std["address"], std["rt"], std["rw"], std["hamlet"], std["father_name"],
				std["mother_name"], std["residence_status"], string(customBytes),
			)
			if err == nil {
				imported++
			} else {
				skipped++
			}
		}
	}

	if err := tx.Commit(); err != nil {
		setFlash(w, "error", "Gagal menyimpan hasil import.")
		http.Redirect(w, r, "/warga/import", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", fmt.Sprintf("Import selesai: %d warga baru, %d diperbarui, %d dilewati.", imported, updated, skipped))
	http.Redirect(w, r, "/warga", http.StatusSeeOther)
}

var kkExportHeaders = []string{
	"No. KK", "Nama Kepala Keluarga", "Alamat (Desa)", "Alamat Lengkap", "Dusun",
	"RT", "RW", "Kode Pos", "Kecamatan", "Kabupaten/Kota", "Provinsi",
	"Dikeluarkan Tanggal", "No Urut", "Nama Lengkap", "NIK", "Jenis Kelamin",
	"Tempat Lahir", "Tanggal Lahir (YYYY-MM-DD)", "Agama", "Pendidikan",
	"Jenis Pekerjaan", "Golongan Darah", "Status Perkawinan",
	"Tanggal Perkawinan (YYYY-MM-DD)", "Status Hubungan Dalam Keluarga",
	"Kewarganegaraan", "No. Paspor", "No. KITAP", "NIK Ayah", "Nama Ayah",
	"Tanggal Lahir Ayah (YYYY-MM-DD)", "NIK Ibu", "Nama Ibu",
	"Tanggal Lahir Ibu (YYYY-MM-DD)", "Nama Berkas PDF",
}

func (s *Server) extraCitizenFields() []model.CitizenField {
	builtinKK := map[string]bool{
		"nama_kepala_keluarga": true, "alamat_desa": true, "kode_pos": true,
		"kecamatan": true, "kabupaten_kota": true, "provinsi": true,
		"dikeluarkan_tanggal": true, "no_urut_kk": true, "tanggal_perkawinan": true,
		"hubungan_keluarga": true, "no_paspor": true, "no_kitap": true,
		"nik_ayah": true, "tgl_lahir_ayah": true, "nik_ibu": true,
		"tgl_lahir_ibu": true, "nama_berkas_pdf": true,
	}
	var extra []model.CitizenField
	for _, f := range s.listCitizenFields() {
		if !builtinKK[f.FieldKey] {
			extra = append(extra, f)
		}
	}
	return extra
}

func (s *Server) handleCitizensExcelTemplate(w http.ResponseWriter, r *http.Request) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Data KK Lengkap"
	f.SetSheetName(f.GetSheetName(0), sheet)

	col := 1
	for _, h := range kkExportHeaders {
		cell, _ := excelize.CoordinatesToCellName(col, 1)
		_ = f.SetCellValue(sheet, cell, h)
		col++
	}
	for _, ef := range s.extraCitizenFields() {
		cell, _ := excelize.CoordinatesToCellName(col, 1)
		_ = f.SetCellValue(sheet, cell, ef.Label)
		col++
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="template-data-warga.xlsx"`)
	_ = f.Write(w)
}

func (s *Server) handleCitizensExport(w http.ResponseWriter, r *http.Request) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Data KK Lengkap"
	f.SetSheetName(f.GetSheetName(0), sheet)

	extraFields := s.extraCitizenFields()
	col := 1
	for _, h := range kkExportHeaders {
		cell, _ := excelize.CoordinatesToCellName(col, 1)
		_ = f.SetCellValue(sheet, cell, h)
		col++
	}
	for _, ef := range extraFields {
		cell, _ := excelize.CoordinatesToCellName(col, 1)
		_ = f.SetCellValue(sheet, cell, ef.Label)
		col++
	}

	rows, err := s.db.Query(
		`SELECT nik, no_kk, full_name, gender, birth_place, birth_date, religion, marital_status,
		        education, occupation, blood_type, citizenship, address, rt, rw, hamlet,
		        father_name, mother_name, residence_status, custom_data
		   FROM citizens ORDER BY id ASC`,
	)
	if err == nil {
		defer rows.Close()
		rowIdx := 2
		for rows.Next() {
			var nik, noKK, name, gender, bp, bd, rel, mar, edu, occ, bt, cit, addr, rt, rw, ham, fn, mn, st, cj string
			if err := rows.Scan(&nik, &noKK, &name, &gender, &bp, &bd, &rel, &mar, &edu, &occ, &bt, &cit, &addr, &rt, &rw, &ham, &fn, &mn, &st, &cj); err != nil {
				continue
			}
			cm := map[string]string{}
			_ = json.Unmarshal([]byte(cj), &cm)
			vals := []string{
				noKK, cm["nama_kepala_keluarga"], cm["alamat_desa"], addr, ham,
				rt, rw, cm["kode_pos"], cm["kecamatan"], cm["kabupaten_kota"], cm["provinsi"],
				cm["dikeluarkan_tanggal"], cm["no_urut_kk"], name, nik, gender,
				bp, bd, rel, edu, occ, bt, mar,
				cm["tanggal_perkawinan"], cm["hubungan_keluarga"], cit,
				cm["no_paspor"], cm["no_kitap"], cm["nik_ayah"], fn,
				cm["tgl_lahir_ayah"], cm["nik_ibu"], mn, cm["tgl_lahir_ibu"], cm["nama_berkas_pdf"],
			}
			cIdx := 1
			for _, v := range vals {
				cell, _ := excelize.CoordinatesToCellName(cIdx, rowIdx)
				_ = f.SetCellValue(sheet, cell, sanitizeExcelCell(v))
				cIdx++
			}
			for _, ef := range extraFields {
				cell, _ := excelize.CoordinatesToCellName(cIdx, rowIdx)
				_ = f.SetCellValue(sheet, cell, sanitizeExcelCell(cm[ef.FieldKey]))
				cIdx++
			}
			rowIdx++
		}
	}

	fname := fmt.Sprintf("data-warga-%s.xlsx", time.Now().Format("20060102"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fname+`"`)
	_ = f.Write(w)
}

func normalizeHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, "/", " ")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func mapStandardHeader(h string) string {
	switch h {
	case "nik", "no nik", "nomor nik":
		return "nik"
	case "no kk", "nokk", "nomor kk", "kk":
		return "no_kk"
	case "nama", "nama lengkap", "full name":
		return "full_name"
	case "jk", "jenis kelamin", "kelamin", "gender":
		return "gender"
	case "tempat lahir", "tmp lahir":
		return "birth_place"
	case "tanggal lahir", "tgl lahir", "birth date":
		return "birth_date"
	case "agama", "religion":
		return "religion"
	case "status kawin", "status perkawinan", "perkawinan", "marital status":
		return "marital_status"
	case "pendidikan", "pendidikan terakhir", "education":
		return "education"
	case "pekerjaan", "jenis pekerjaan", "occupation":
		return "occupation"
	case "golongan darah", "gol darah", "blood type":
		return "blood_type"
	case "kewarganegaraan", "warga negara", "citizenship":
		return "citizenship"
	case "alamat", "alamat lengkap", "address":
		return "address"
	case "rt":
		return "rt"
	case "rw":
		return "rw"
	case "dusun", "padukuhan", "kampung", "hamlet":
		return "hamlet"
	case "nama ayah", "ayah", "father name":
		return "father_name"
	case "nama ibu", "ibu", "mother name":
		return "mother_name"
	case "status penduduk", "status":
		return "residence_status"
	case "tanggal lahir (yyyy-mm-dd)", "tgl lahir (yyyy-mm-dd)":
		return "birth_date"
	default:
		return ""
	}
}
