package handler

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"arsip-surat/internal/docengine"
	"arsip-surat/internal/model"
)

func (s *Server) listTemplates(onlyActive bool) []model.LetterTemplate {
	query := `SELECT id, code, name, category, classification_code, number_format, description,
	                 engine, filename, html_content, form_fields, header_mode, placeholders, is_active, created_at, updated_at
	            FROM letter_templates`
	if onlyActive {
		query += ` WHERE is_active = 1`
	}
	query += ` ORDER BY engine DESC, name ASC`

	rows, err := s.db.Query(query)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []model.LetterTemplate
	for rows.Next() {
		var t model.LetterTemplate
		var ffJSON, phJSON string
		var active int
		if err := rows.Scan(
			&t.ID, &t.Code, &t.Name, &t.Category, &t.ClassificationCode, &t.NumberFormat,
			&t.Description, &t.Engine, &t.Filename, &t.HTMLContent, &ffJSON, &t.HeaderMode,
			&phJSON, &active, &t.CreatedAt, &t.UpdatedAt,
		); err == nil {
			t.IsActive = active == 1
			if t.Engine == "" {
				t.Engine = "docx"
			}
			_ = json.Unmarshal([]byte(ffJSON), &t.FormFields)
			for i := range t.FormFields {
				t.FormFields[i].InputName = docengine.NormalizeTagKey(t.FormFields[i].Code)
			}
			_ = json.Unmarshal([]byte(phJSON), &t.Placeholders)
			list = append(list, t)
		}
	}
	return list
}

func (s *Server) getTemplate(id int64) (*model.LetterTemplate, error) {
	var t model.LetterTemplate
	var ffJSON, phJSON string
	var active int
	err := s.db.QueryRow(
		`SELECT id, code, name, category, classification_code, number_format, description,
		        engine, filename, html_content, form_fields, header_mode, placeholders, is_active, created_at, updated_at
		   FROM letter_templates WHERE id = ?`,
		id,
	).Scan(
		&t.ID, &t.Code, &t.Name, &t.Category, &t.ClassificationCode, &t.NumberFormat,
		&t.Description, &t.Engine, &t.Filename, &t.HTMLContent, &ffJSON, &t.HeaderMode,
		&phJSON, &active, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	t.IsActive = active == 1
	if t.Engine == "" {
		t.Engine = "docx"
	}
	_ = json.Unmarshal([]byte(ffJSON), &t.FormFields)
	for i := range t.FormFields {
		t.FormFields[i].InputName = docengine.NormalizeTagKey(t.FormFields[i].Code)
	}
	_ = json.Unmarshal([]byte(phJSON), &t.Placeholders)
	return &t, nil
}

func (s *Server) listClassifications() []model.Classification {
	rows, err := s.db.Query(`SELECT id, code, name, description FROM classifications ORDER BY code ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []model.Classification
	for rows.Next() {
		var c model.Classification
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Description); err == nil {
			list = append(list, c)
		}
	}
	return list
}

func (s *Server) handleTemplatesList(w http.ResponseWriter, r *http.Request) {
	all := s.listTemplates(false)
	engineFilter := strings.TrimSpace(r.URL.Query().Get("engine"))
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

	var filtered []model.LetterTemplate
	docxCount, htmlCount := 0, 0
	for _, t := range all {
		if t.Engine == "html" {
			htmlCount++
		} else {
			docxCount++
		}
		if engineFilter != "" && t.Engine != engineFilter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(t.Name), q) && !strings.Contains(strings.ToLower(t.Code), q) && !strings.Contains(strings.ToLower(t.Category), q) {
			continue
		}
		filtered = append(filtered, t)
	}

	s.render(w, r, "templates.html", map[string]interface{}{
		"Title":           "Template Surat",
		"Templates":       filtered,
		"DocxCount":       docxCount,
		"HTMLCount":       htmlCount,
		"EngineFilter":    engineFilter,
		"Query":           r.URL.Query().Get("q"),
		"Classifications": s.listClassifications(),
		"CustomFields":    s.listCitizenFields(),
	})
}

func (s *Server) handleTemplateCreate(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.FormValue("code")))
	name := strings.TrimSpace(r.FormValue("name"))
	category := strings.TrimSpace(r.FormValue("category"))
	classCode := strings.TrimSpace(r.FormValue("classification_code"))
	numFmt := strings.TrimSpace(r.FormValue("number_format"))
	desc := strings.TrimSpace(r.FormValue("description"))

	if code == "" || name == "" {
		setFlash(w, "error", "Kode dan nama template wajib diisi.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	if category == "" {
		category = "Surat Keterangan"
	}
	if numFmt == "" {
		numFmt = "{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}"
	}

	file, header, err := r.FormFile("docx_file")
	if err != nil {
		setFlash(w, "error", "Upload file template Word (.docx) wajib diisi.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	defer file.Close()

	saved, err := saveUploadedFile(file, header, s.cfg.TemplateDir, map[string]bool{".docx": true}, s.cfg.MaxUploadMB<<20)
	if err != nil {
		setFlash(w, "error", err.Error())
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}

	fullPath := filepath.Join(s.cfg.TemplateDir, saved)
	placeholders, err := docengine.ExtractPlaceholders(fullPath)
	if err != nil {
		safeRemoveFile(s.cfg.TemplateDir, saved)
		setFlash(w, "error", "File .docx tidak valid atau tidak dapat dipindai.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	phBytes, _ := json.Marshal(placeholders)

	_, err = s.db.Exec(
		`INSERT INTO letter_templates (code, name, category, classification_code, number_format, description, engine, filename, html_content, form_fields, header_mode, placeholders, is_active)
		 VALUES (?, ?, ?, ?, ?, ?, 'docx', ?, '', '[]', 1, ?, 1)`,
		code, name, category, classCode, numFmt, desc, saved, string(phBytes),
	)
	if err != nil {
		safeRemoveFile(s.cfg.TemplateDir, saved)
		setFlash(w, "error", "Kode template '"+code+"' sudah digunakan.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}

	setFlash(w, "success", fmt.Sprintf("Template Word '%s' ditambahkan (%d variabel terdeteksi).", name, len(placeholders)))
	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (s *Server) handleTemplateCreateHTML(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.FormValue("code")))
	name := strings.TrimSpace(r.FormValue("name"))
	category := strings.TrimSpace(r.FormValue("category"))
	classCode := strings.TrimSpace(r.FormValue("classification_code"))
	numFmt := strings.TrimSpace(r.FormValue("number_format"))
	desc := strings.TrimSpace(r.FormValue("description"))
	htmlContent := r.FormValue("html_content")
	headerMode := 1
	if r.FormValue("header_mode") == "0" {
		headerMode = 0
	}

	if code == "" || name == "" || strings.TrimSpace(htmlContent) == "" {
		setFlash(w, "error", "Kode, nama, dan isi template wajib diisi.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	if category == "" {
		category = "Surat Layanan"
	}
	if numFmt == "" {
		numFmt = "{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}"
	}

	ph := docengine.ExtractHTMLPlaceholders(htmlContent)
	phBytes, _ := json.Marshal(ph)

	_, err := s.db.Exec(
		`INSERT INTO letter_templates (code, name, category, classification_code, number_format, description, engine, filename, html_content, form_fields, header_mode, placeholders, is_active)
		 VALUES (?, ?, ?, ?, ?, ?, 'html', '', ?, '[]', ?, ?, 1)`,
		code, name, category, classCode, numFmt, desc, htmlContent, headerMode, string(phBytes),
	)
	if err != nil {
		setFlash(w, "error", "Kode template '"+code+"' sudah digunakan.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", fmt.Sprintf("Template '%s' berhasil ditambahkan.", name))
	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (s *Server) handleTemplateEditPage(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	tpl, err := s.getTemplate(id)
	if err != nil {
		setFlash(w, "error", "Template tidak ditemukan.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	s.render(w, r, "template_edit.html", map[string]interface{}{
		"Title":           "Edit Template: " + tpl.Name,
		"Template":        tpl,
		"Classifications": s.listClassifications(),
		"CustomFields":    s.listCitizenFields(),
	})
}

func (s *Server) handleTemplateUpdateHTML(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	name := strings.TrimSpace(r.FormValue("name"))
	category := strings.TrimSpace(r.FormValue("category"))
	classCode := strings.TrimSpace(r.FormValue("classification_code"))
	numFmt := strings.TrimSpace(r.FormValue("number_format"))
	desc := strings.TrimSpace(r.FormValue("description"))
	htmlContent := r.FormValue("html_content")
	headerMode := 1
	if r.FormValue("header_mode") == "0" {
		headerMode = 0
	}

	if name == "" || strings.TrimSpace(htmlContent) == "" {
		setFlash(w, "error", "Nama dan isi HTML template wajib diisi.")
		http.Redirect(w, r, fmt.Sprintf("/templates/%d/edit", id), http.StatusSeeOther)
		return
	}

	ph := docengine.ExtractHTMLPlaceholders(htmlContent)
	phBytes, _ := json.Marshal(ph)

	_, err := s.db.Exec(
		`UPDATE letter_templates
		    SET name = ?, category = ?, classification_code = ?, number_format = ?,
		        description = ?, html_content = ?, header_mode = ?, placeholders = ?,
		        updated_at = datetime('now','localtime')
		  WHERE id = ?`,
		name, category, classCode, numFmt, desc, htmlContent, headerMode, string(phBytes), id,
	)
	if err != nil {
		setFlash(w, "error", "Gagal menyimpan perubahan template.")
		http.Redirect(w, r, fmt.Sprintf("/templates/%d/edit", id), http.StatusSeeOther)
		return
	}
	setFlash(w, "success", fmt.Sprintf("Template '%s' berhasil diperbarui (%d variabel).", name, len(ph)))
	http.Redirect(w, r, fmt.Sprintf("/templates/%d/edit", id), http.StatusSeeOther)
}

func (s *Server) handleTemplateUpdate(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	tpl, err := s.getTemplate(id)
	if err != nil {
		setFlash(w, "error", "Template tidak ditemukan.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}

	code := strings.ToUpper(strings.TrimSpace(r.FormValue("code")))
	name := strings.TrimSpace(r.FormValue("name"))
	category := strings.TrimSpace(r.FormValue("category"))
	classCode := strings.TrimSpace(r.FormValue("classification_code"))
	numFmt := strings.TrimSpace(r.FormValue("number_format"))
	desc := strings.TrimSpace(r.FormValue("description"))

	if code == "" || name == "" {
		setFlash(w, "error", "Kode dan nama template wajib diisi.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}

	filename := tpl.Filename
	placeholders := tpl.Placeholders

	if file, header, err := r.FormFile("docx_file"); err == nil {
		defer file.Close()
		saved, err := saveUploadedFile(file, header, s.cfg.TemplateDir, map[string]bool{".docx": true}, s.cfg.MaxUploadMB<<20)
		if err != nil {
			setFlash(w, "error", err.Error())
			http.Redirect(w, r, "/templates", http.StatusSeeOther)
			return
		}
		ph, err := docengine.ExtractPlaceholders(filepath.Join(s.cfg.TemplateDir, saved))
		if err != nil {
			safeRemoveFile(s.cfg.TemplateDir, saved)
			setFlash(w, "error", "File .docx pengganti tidak valid.")
			http.Redirect(w, r, "/templates", http.StatusSeeOther)
			return
		}
		safeRemoveFile(s.cfg.TemplateDir, filename)
		filename = saved
		placeholders = ph
	}

	phBytes, _ := json.Marshal(placeholders)
	_, err = s.db.Exec(
		`UPDATE letter_templates
		    SET code = ?, name = ?, category = ?, classification_code = ?, number_format = ?,
		        description = ?, filename = ?, placeholders = ?, updated_at = datetime('now','localtime')
		  WHERE id = ?`,
		code, name, category, classCode, numFmt, desc, filename, string(phBytes), id,
	)
	if err != nil {
		setFlash(w, "error", "Gagal memperbarui template.")
		http.Redirect(w, r, "/templates", http.StatusSeeOther)
		return
	}
	setFlash(w, "success", "Template berhasil diperbarui.")
	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (s *Server) handleTemplateToggle(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	_, _ = s.db.Exec(`UPDATE letter_templates SET is_active = CASE WHEN is_active = 1 THEN 0 ELSE 1 END WHERE id = ?`, id)
	setFlash(w, "success", "Status template diperbarui.")
	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (s *Server) handleTemplateDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	tpl, err := s.getTemplate(id)
	if err == nil && tpl.Filename != "" {
		safeRemoveFile(s.cfg.TemplateDir, tpl.Filename)
	}
	_, _ = s.db.Exec(`DELETE FROM letter_templates WHERE id = ?`, id)
	setFlash(w, "success", "Template surat telah dihapus.")
	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (s *Server) handleTemplateDownload(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	tpl, err := s.getTemplate(id)
	if err != nil || tpl.Filename == "" {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(s.cfg.TemplateDir, filepath.Base(tpl.Filename))
	if !isPathInside(s.cfg.TemplateDir, target) {
		http.NotFound(w, r)
		return
	}
	downloadName := sanitizeDownloadName(slugify(tpl.Name) + ".docx")
	w.Header().Set("Content-Disposition", `attachment; filename="`+downloadName+`"`)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	http.ServeFile(w, r, target)
}

func (s *Server) handleTemplatePreview(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	tpl, err := s.getTemplate(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if tpl.Engine != "html" {
		http.Redirect(w, r, fmt.Sprintf("/templates/%d/download", id), http.StatusSeeOther)
		return
	}
	settings := s.loadSettings()
	paperCode, paperCSS, paperW, paperH, paperMargin := resolvePaperSize(r.URL.Query().Get("paper"), settings.DefaultPaperSize)
	// Render template as-is (without filling any citizen values), stripping only <script> tags.
	rawHTML := docengine.RenderHTMLTemplate(tpl.HTMLContent, map[string]string{})
	s.render(w, r, "letter_print.html", map[string]interface{}{
		"Title":        "Preview Template — " + tpl.Name,
		"TemplateName": tpl.Name,
		"CitizenName":  "",
		"LetterNumber": "PREVIEW TEMPLATE (" + tpl.Code + ")",
		"ShowHeader":   tpl.HeaderMode == 1,
		"BodyHTML":     template.HTML(rawHTML),
		"BackURL":      "/templates",
		"PaperCode":    paperCode,
		"PaperCSS":     paperCSS,
		"PaperWidth":   paperW,
		"PaperHeight":  paperH,
		"PaperMargin":  paperMargin,
	})
}

func (s *Server) autoPlaceholderKeys() map[string]bool {
	autoKeys := map[string]bool{
		"nik": true, "no_kk": true, "nama": true, "nama_lengkap": true,
		"jenis_kelamin": true, "tempat_lahir": true, "tanggal_lahir": true, "ttl": true,
		"agama": true, "status_kawin": true, "pendidikan": true, "pendidikan_kk": true,
		"pekerjaan": true, "golongan_darah": true, "kewarganegaraan": true, "warga_negara": true,
		"alamat": true, "alamat_lengkap": true, "rt": true, "rw": true, "dusun": true,
		"nama_ayah": true, "nama_ibu": true, "kepala_kk": true, "status_penduduk": true,
		"nama_desa": true, "sebutan_desa": true, "kecamatan": true, "nama_kecamatan": true,
		"kabupaten": true, "nama_kabupaten": true, "sebutan_kabupaten": true,
		"provinsi": true, "nama_provinsi": true, "kode_desa": true, "alamat_desa": true,
		"telepon_desa": true, "email_desa": true,
		"nama_kades": true, "jabatan_kades": true, "nip_kades": true,
		"nama_sekdes": true, "nip_sekdes": true,
		"nama_pamong": true, "jabatan": true, "nip_pamong": true, "sebutan_nip_desa": true,
		"atas_nama": true, "nomor_surat": true, "format_nomor_surat": true,
		"judul_surat": true, "tanggal_surat": true, "tgl_surat": true,
		"tahun": true, "bulan_romawi": true,
		"qr_code": true, "qr_bsre": true, "qr_tte": true,
	}
	for _, cf := range s.listCitizenFields() {
		autoKeys[strings.ToLower(cf.FieldKey)] = true
	}
	return autoKeys
}

func (s *Server) handleGeneratePage(w http.ResponseWriter, r *http.Request) {
	templates := s.listTemplates(true)
	selectedID := parseInt64(r.URL.Query().Get("template_id"))
	var selected *model.LetterTemplate
	for i := range templates {
		if templates[i].ID == selectedID {
			selected = &templates[i]
			break
		}
	}
	if selected == nil && len(templates) > 0 {
		selected = &templates[0]
	}

	autoKeys := s.autoPlaceholderKeys()
	var manualFields []string
	var suggestedNumber string
	formFieldKeys := map[string]bool{}
	if selected != nil {
		for _, ff := range selected.FormFields {
			formFieldKeys[ff.InputName] = true
		}
		for _, p := range selected.Placeholders {
			lp := strings.ToLower(p)
			if !autoKeys[lp] && !formFieldKeys[lp] {
				manualFields = append(manualFields, p)
			}
		}
		suggestedNumber = s.nextNumberForTemplate(selected, time.Now())
	}

	rows, err := s.db.Query(
		`SELECT h.id, COALESCE(h.template_id,0), h.template_name, COALESCE(h.citizen_id,0),
		        h.citizen_name, h.citizen_nik, h.letter_number, COALESCE(h.output_type,'docx'),
		        h.filename, COALESCE(h.created_by,0), COALESCE(u.full_name,'-'), h.created_at
		   FROM letter_history h
		   LEFT JOIN users u ON u.id = h.created_by
		  ORDER BY h.id DESC LIMIT 20`,
	)
	var history []model.LetterHistory
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var h model.LetterHistory
			if err := rows.Scan(
				&h.ID, &h.TemplateID, &h.TemplateName, &h.CitizenID,
				&h.CitizenName, &h.CitizenNIK, &h.LetterNumber, &h.OutputType,
				&h.Filename, &h.CreatedBy, &h.CreatorName, &h.CreatedAt,
			); err == nil {
				history = append(history, h)
			}
		}
	}

	s.render(w, r, "generate.html", map[string]interface{}{
		"Title":           "Buat & Cetak Surat",
		"Templates":       templates,
		"Selected":        selected,
		"ManualFields":    manualFields,
		"SuggestedNumber": suggestedNumber,
		"Today":           time.Now().Format("2006-01-02"),
		"History":         history,
		"Officials":       s.listOfficials(),
	})
}

func (s *Server) nextNumberForTemplate(tpl *model.LetterTemplate, t time.Time) string {
	return s.nextNumberByScope(tpl.NumberFormat, tpl.ClassificationCode, "service", tpl.ID, t)
}

func (s *Server) nextOutgoingNumber(pattern, classCode string, t time.Time) string {
	return s.nextNumberByScope(pattern, classCode, "outgoing", 0, t)
}

// nextNumberByScope computes sequential letter number honoring the 4 OpenSID numbering modes:
//   - per_service_all    : separate sequences for incoming, outgoing (non-service), and all service letters combined
//   - per_service_type   : separate sequences for incoming, outgoing (non-service), and each service template type
//   - global             : one combined sequence across incoming, outgoing, and all service letters
//   - per_classification : separate sequence per classification code across incoming and outgoing letters
func (s *Server) nextNumberByScope(pattern, classCode, scope string, templateID int64, t time.Time) string {
	mode := s.loadSettings().NumberingMode
	yearPrefix := fmt.Sprintf("%d-%%", t.Year())
	seq := 0

	switch mode {
	case "global":
		var inC, outC int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters WHERE received_date LIKE ?`, yearPrefix).Scan(&inC)
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_date LIKE ?`, yearPrefix).Scan(&outC)
		seq = inC + outC
	case "per_classification":
		var inC, outC int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters WHERE received_date LIKE ? AND classification = ?`, yearPrefix, classCode).Scan(&inC)
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_date LIKE ? AND classification = ?`, yearPrefix, classCode).Scan(&outC)
		seq = inC + outC
	case "per_service_type":
		if scope == "service" && templateID > 0 {
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM letter_history WHERE strftime('%Y', created_at) = ? AND template_id = ?`, fmt.Sprintf("%d", t.Year()), templateID).Scan(&seq)
		} else {
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_date LIKE ? AND (template_id IS NULL OR template_id = 0)`, yearPrefix).Scan(&seq)
		}
	default: // per_service_all
		if scope == "service" {
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM letter_history WHERE strftime('%Y', created_at) = ?`, fmt.Sprintf("%d", t.Year())).Scan(&seq)
		} else {
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_date LIKE ? AND (template_id IS NULL OR template_id = 0)`, yearPrefix).Scan(&seq)
		}
	}

	pat := pattern
	if strings.TrimSpace(pat) == "" {
		pat = "{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}"
	}
	pat = strings.ReplaceAll(pat, "[kode_surat]", "{{kode}}")
	pat = strings.ReplaceAll(pat, "[nomor_urut]", "{{urut}}")
	pat = strings.ReplaceAll(pat, "[kode_desa]", classCode)
	pat = strings.ReplaceAll(pat, "[bulan_romawi]", "{{bulan_romawi}}")
	pat = strings.ReplaceAll(pat, "[tahun]", "{{tahun}}")
	// Avoid silently colliding with an already-issued outgoing letter number.
	for attempt := 0; attempt < 200; attempt++ {
		candidate := formatLetterNumber(pat, classCode, seq+1+attempt, t)
		var exists int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_number = ?`, candidate).Scan(&exists)
		if exists == 0 {
			return candidate
		}
	}
	return formatLetterNumber(pat, classCode, seq+1, t)
}

func (s *Server) buildLetterValues(tpl *model.LetterTemplate, citizenID int64, letterNumber, letterDateStr string, letterTime time.Time, r *http.Request) (map[string]string, string, string) {
	settings := s.loadSettings()
	tglIndo := formatIndonesianDate(letterDateStr)

	values := map[string]string{
		"nama_desa":          settings.VillageName,
		"sebutan_desa":       "Desa",
		"kecamatan":          settings.District,
		"nama_kecamatan":     settings.District,
		"kabupaten":          settings.Regency,
		"nama_kabupaten":     settings.Regency,
		"sebutan_kabupaten":  "Kabupaten",
		"provinsi":           settings.Province,
		"nama_provinsi":      settings.Province,
		"kode_desa":          settings.VillageCode,
		"alamat_desa":        settings.Address,
		"telepon_desa":       settings.Phone,
		"email_desa":         settings.Email,
		"nama_kades":         settings.HeadName,
		"jabatan_kades":      settings.HeadTitle,
		"nip_kades":          settings.HeadNIP,
		"nama_sekdes":        settings.SecretaryName,
		"nip_sekdes":         settings.SecretaryNIP,
		"nama_pamong":        settings.HeadName,
		"jabatan":            settings.HeadTitle,
		"nip_pamong":         settings.HeadNIP,
		"sebutan_nip_desa":   "NIP/NIAP",
		"atas_nama":          "",
		"sebutan_kecamatan":   "Kecamatan",
		"sebutan_dusun":       "Dusun",
		"sebutan_kepala_desa": settings.HeadTitle,
		"kode_surat":          tpl.ClassificationCode,
		"judul_surat":         strings.ToUpper(tpl.Name),
		"nomor_surat":         letterNumber,
		"nomer_surat":         letterNumber,
		"format_nomor_surat":  letterNumber,
		"tanggal_surat":       tglIndo,
		"tgl_surat":           tglIndo,
		"tahun":               fmt.Sprintf("%d", letterTime.Year()),
		"bulan_romawi":        romanMonth(letterTime.Month()),
		"nik_ayah":            "-",
		"nik_ibu":             "-",
	}

	citizenName := "Umum / Tanpa Data Warga"
	citizenNIK := ""
	if citizenID > 0 {
		var c model.Citizen
		var customJSON string
		err := s.db.QueryRow(
			`SELECT id, nik, no_kk, full_name, gender, birth_place, birth_date, religion, marital_status,
			        education, occupation, blood_type, citizenship, address, rt, rw, hamlet,
			        father_name, mother_name, residence_status, custom_data
			   FROM citizens WHERE id = ?`,
			citizenID,
		).Scan(
			&c.ID, &c.NIK, &c.NoKK, &c.FullName, &c.Gender, &c.BirthPlace, &c.BirthDate,
			&c.Religion, &c.MaritalStatus, &c.Education, &c.Occupation, &c.BloodType, &c.Citizenship,
			&c.Address, &c.RT, &c.RW, &c.Hamlet, &c.FatherName, &c.MotherName, &c.ResidenceStatus, &customJSON,
		)
		if err == nil {
			citizenName = c.FullName
			citizenNIK = c.NIK
			tglLahir := formatIndonesianDate(c.BirthDate)
			ttl := strings.Trim(c.BirthPlace+", "+tglLahir, ", ")
			alamatLengkap := strings.TrimSpace(c.Address)
			lowerAddr := strings.ToLower(alamatLengkap)
			if (c.RT != "" || c.RW != "") && !strings.Contains(lowerAddr, "rt ") {
				alamatLengkap += " RT " + c.RT + "/RW " + c.RW
			}
			if c.Hamlet != "" && !strings.Contains(lowerAddr, strings.ToLower(c.Hamlet)) {
				alamatLengkap += ", " + c.Hamlet
			}
			values["nik"] = c.NIK
			values["no_kk"] = c.NoKK
			values["nama"] = c.FullName
			values["nama_lengkap"] = c.FullName
			values["jenis_kelamin"] = c.Gender
			values["tempat_lahir"] = c.BirthPlace
			values["tempatlahir"] = c.BirthPlace
			values["tanggal_lahir"] = tglLahir
			values["tanggallahir"] = tglLahir
			values["ttl"] = ttl
			if c.BirthDate != "" {
				if bt, err := time.Parse("2006-01-02", c.BirthDate); err == nil {
					age := letterTime.Year() - bt.Year()
					if letterTime.YearDay() < bt.YearDay() {
						age--
					}
					if age >= 0 {
						values["usia"] = fmt.Sprintf("%d Tahun", age)
					}
				}
			}
			values["agama"] = c.Religion
			values["status_kawin"] = c.MaritalStatus
			values["pendidikan"] = c.Education
			values["pendidikan_kk"] = c.Education
			values["pekerjaan"] = c.Occupation
			values["golongan_darah"] = c.BloodType
			values["kewarganegaraan"] = c.Citizenship
			values["warga_negara"] = c.Citizenship
			values["alamat"] = c.Address
			values["alamat_lengkap"] = strings.TrimSpace(alamatLengkap)
			values["rt"] = c.RT
			values["nama_rt"] = c.RT
			values["rw"] = c.RW
			values["nama_rw"] = c.RW
			values["dusun"] = c.Hamlet
			values["nama_dusun"] = c.Hamlet
			values["nama_ayah"] = c.FatherName
			values["nama_ibu"] = c.MotherName
			values["kepala_kk"] = c.FullName
			values["status_penduduk"] = c.ResidenceStatus

			cm := map[string]string{}
			_ = json.Unmarshal([]byte(customJSON), &cm)
			for k, v := range cm {
				values[strings.ToLower(k)] = v
			}
			if v := strings.TrimSpace(cm["tanggal_perkawinan"]); v != "" {
				values["tanggalperkawinan"] = formatIndonesianDate(v)
			}
			if v := strings.TrimSpace(cm["tgl_lahir_ayah"]); v != "" {
				values["tanggallahir_ayah"] = formatIndonesianDate(v)
				values["ttl_ayah"] = formatIndonesianDate(v)
			}
			if v := strings.TrimSpace(cm["tgl_lahir_ibu"]); v != "" {
				values["tanggallahir_ibu"] = formatIndonesianDate(v)
				values["ttl_ibu"] = formatIndonesianDate(v)
			}
			if strings.TrimSpace(values["nik_ayah"]) == "" {
				values["nik_ayah"] = "-"
			}
			if strings.TrimSpace(values["nik_ibu"]) == "" {
				values["nik_ibu"] = "-"
			}
		}
	}

	if err := r.ParseForm(); err == nil {
		for k, vals := range r.PostForm {
			if strings.HasPrefix(k, "var_") && len(vals) > 0 {
				varName := strings.ToLower(strings.TrimPrefix(k, "var_"))
				values[varName] = strings.TrimSpace(vals[0])
			}
		}
		// Signer mode: kades (default), an (a.n. Kepala Desa), ub (u.b. Sekretaris Desa)
		signerMode := strings.TrimSpace(r.FormValue("signer_mode"))
		customTitle := strings.TrimSpace(r.FormValue("signer_title"))
		customName := strings.TrimSpace(r.FormValue("signer_name"))
		customNIP := strings.TrimSpace(r.FormValue("signer_nip"))

		// If user picked a saved official from master data, prefill blank fields.
		if offID := parseInt64(r.FormValue("signer_official_id")); offID > 0 {
			var oName, oTitle, oNIP string
			if err := s.db.QueryRow(`SELECT name, title, nip FROM officials WHERE id = ?`, offID).Scan(&oName, &oTitle, &oNIP); err == nil {
				if customName == "" {
					customName = oName
				}
				if customTitle == "" {
					customTitle = oTitle
				}
				if customNIP == "" {
					customNIP = oNIP
				}
			}
		}

		switch signerMode {
		case "kades":
			if customName != "" {
				values["nama_pamong"] = customName
			}
			if customTitle != "" {
				values["jabatan"] = customTitle
			}
			if customNIP != "" {
				values["nip_pamong"] = customNIP
			}
		case "an":
			values["atas_nama"] = "a.n. " + settings.HeadTitle
			if customTitle != "" {
				values["jabatan"] = customTitle
			} else {
				values["jabatan"] = "Sekretaris Desa"
			}
			if customName != "" {
				values["nama_pamong"] = customName
			} else {
				values["nama_pamong"] = settings.SecretaryName
			}
			if customNIP != "" {
				values["nip_pamong"] = customNIP
			} else {
				values["nip_pamong"] = settings.SecretaryNIP
			}
		case "ub":
			values["atas_nama"] = "a.n. " + settings.HeadTitle + "\nSekretaris Desa\nu.b."
			if customTitle != "" {
				values["jabatan"] = customTitle
			} else {
				values["jabatan"] = "Kasi Pemerintahan"
			}
			if customName != "" {
				values["nama_pamong"] = customName
			} else {
				values["nama_pamong"] = settings.SecretaryName
			}
			if customNIP != "" {
				values["nip_pamong"] = customNIP
			} else {
				values["nip_pamong"] = settings.SecretaryNIP
			}
		}
	}

	return values, citizenName, citizenNIK
}

func (s *Server) handleGenerateSubmit(w http.ResponseWriter, r *http.Request) {
	templateID := parseInt64(r.FormValue("template_id"))
	citizenID := parseInt64(r.FormValue("citizen_id"))
	letterNumber := strings.TrimSpace(r.FormValue("letter_number"))
	letterDateStr := strings.TrimSpace(r.FormValue("letter_date"))
	if letterDateStr == "" {
		letterDateStr = time.Now().Format("2006-01-02")
	}

	tpl, err := s.getTemplate(templateID)
	if err != nil {
		setFlash(w, "error", "Template surat tidak ditemukan.")
		http.Redirect(w, r, "/templates/generate", http.StatusSeeOther)
		return
	}

	letterTime, err := time.Parse("2006-01-02", letterDateStr)
	if err != nil {
		letterTime = time.Now()
	}
	if letterNumber == "" {
		letterNumber = s.nextNumberForTemplate(tpl, letterTime)
	}

	values, citizenName, citizenNIK := s.buildLetterValues(tpl, citizenID, letterNumber, letterDateStr, letterTime, r)

	// Preview mode: render full filled letter without saving history or outgoing register.
	if r.URL.Query().Get("preview") == "1" && tpl.Engine == "html" {
		settings := s.loadSettings()
		paperCode, paperCSS, paperW, paperH, paperMargin := resolvePaperSize(r.URL.Query().Get("paper"), settings.DefaultPaperSize)
		rendered := docengine.RenderHTMLTemplateFilled(tpl.HTMLContent, values)
		s.render(w, r, "letter_print.html", map[string]interface{}{
			"Title":        "Pratinjau — " + tpl.Name + " (" + citizenName + ")",
			"TemplateName": tpl.Name,
			"CitizenName":  citizenName,
			"LetterNumber": letterNumber + " (PRATINJAU)",
			"ShowHeader":   tpl.HeaderMode == 1,
			"BodyHTML":     template.HTML(rendered),
			"BackURL":      fmt.Sprintf("/templates/generate?template_id=%d", tpl.ID),
			"PaperCode":    paperCode,
			"PaperCSS":     paperCSS,
			"PaperWidth":   paperW,
			"PaperHeight":  paperH,
			"PaperMargin":  paperMargin,
		})
		return
	}

	user := getUser(r)
	var cid interface{}
	if citizenID > 0 {
		cid = citizenID
	}

	if r.FormValue("record_outgoing") == "1" {
		outRes, outErr := s.db.Exec(
			`INSERT OR IGNORE INTO outgoing_letters (letter_number, letter_date, recipient, subject, classification, status, notes, attachment, template_id, citizen_id, created_by)
			 VALUES (?, ?, ?, ?, ?, 'Diterbitkan', ?, '', ?, ?, ?)`,
			letterNumber, letterDateStr, citizenName, tpl.Name, tpl.ClassificationCode,
			"Dibuat otomatis dari template "+tpl.Name, tpl.ID, cid, user.ID,
		)
		if outErr == nil {
			if aff, _ := outRes.RowsAffected(); aff == 0 {
				setFlash(w, "error", "Nomor surat '"+letterNumber+"' sudah ada di Buku Surat Keluar. Surat tetap dicetak tanpa menduplikasi agenda.")
			}
		}
	}

	// Engine 1: HTML (OpenSID) -> render snapshot & redirect to A4 print view.
	if tpl.Engine == "html" {
		rendered := docengine.RenderHTMLTemplateFilled(tpl.HTMLContent, values)
		res, err := s.db.Exec(
			`INSERT INTO letter_history (template_id, template_name, citizen_id, citizen_name, citizen_nik, letter_number, output_type, filename, rendered_html, created_by)
			 VALUES (?, ?, ?, ?, ?, ?, 'html', '', ?, ?)`,
			tpl.ID, tpl.Name, cid, citizenName, citizenNIK, letterNumber, rendered, user.ID,
		)
		if err != nil {
			setFlash(w, "error", "Gagal menyimpan arsip cetak surat.")
			http.Redirect(w, r, fmt.Sprintf("/templates/generate?template_id=%d", tpl.ID), http.StatusSeeOther)
			return
		}
		historyID, _ := res.LastInsertId()
		http.Redirect(w, r, fmt.Sprintf("/riwayat-surat/%d/cetak", historyID), http.StatusSeeOther)
		return
	}

	// Engine 2: Word (.docx) -> mail-merge zip XML & download.
	tok, _ := randomToken(5)
	outName := fmt.Sprintf("%s-%s-%s.docx", slugify(tpl.Code), slugify(citizenName), tok)
	srcPath := filepath.Join(s.cfg.TemplateDir, filepath.Base(tpl.Filename))
	dstPath := filepath.Join(s.cfg.GeneratedDir, outName)

	if err := docengine.ReplacePlaceholders(srcPath, dstPath, values); err != nil {
		setFlash(w, "error", "Gagal membuat dokumen surat: "+err.Error())
		http.Redirect(w, r, fmt.Sprintf("/templates/generate?template_id=%d", tpl.ID), http.StatusSeeOther)
		return
	}

	res, err := s.db.Exec(
		`INSERT INTO letter_history (template_id, template_name, citizen_id, citizen_name, citizen_nik, letter_number, output_type, filename, rendered_html, created_by)
		 VALUES (?, ?, ?, ?, ?, ?, 'docx', ?, '', ?)`,
		tpl.ID, tpl.Name, cid, citizenName, citizenNIK, letterNumber, outName, user.ID,
	)
	if err == nil {
		if historyID, err := res.LastInsertId(); err == nil && historyID > 0 {
			http.Redirect(w, r, fmt.Sprintf("/riwayat-surat/%d/download", historyID), http.StatusSeeOther)
			return
		}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+sanitizeDownloadName(outName)+`"`)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	http.ServeFile(w, r, dstPath)
}

func (s *Server) handleHistoryDownload(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var filename, tplName, citizenName string
	err := s.db.QueryRow(
		`SELECT filename, template_name, citizen_name FROM letter_history WHERE id = ?`, id,
	).Scan(&filename, &tplName, &citizenName)
	if err != nil || filename == "" {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(s.cfg.GeneratedDir, filepath.Base(filename))
	if !isPathInside(s.cfg.GeneratedDir, target) {
		http.NotFound(w, r)
		return
	}
	dlName := sanitizeDownloadName(slugify(tplName) + "-" + slugify(citizenName) + ".docx")
	w.Header().Set("Content-Disposition", `attachment; filename="`+dlName+`"`)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	http.ServeFile(w, r, target)
}

func (s *Server) handleHistoryPrint(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var tplName, citizenName, letterNumber, renderedHTML string
	var templateID int64
	err := s.db.QueryRow(
		`SELECT COALESCE(template_id,0), template_name, citizen_name, letter_number, rendered_html
		   FROM letter_history WHERE id = ?`, id,
	).Scan(&templateID, &tplName, &citizenName, &letterNumber, &renderedHTML)
	if err != nil || renderedHTML == "" {
		http.NotFound(w, r)
		return
	}
	showHeader := true
	if templateID > 0 {
		var hm int
		if err := s.db.QueryRow(`SELECT header_mode FROM letter_templates WHERE id = ?`, templateID).Scan(&hm); err == nil {
			showHeader = hm == 1
		}
	}
	settings := s.loadSettings()
	paperCode, paperCSS, paperW, paperH, paperMargin := resolvePaperSize(r.URL.Query().Get("paper"), settings.DefaultPaperSize)
	backURL := "/templates/generate"
	if templateID > 0 {
		backURL = fmt.Sprintf("/templates/generate?template_id=%d", templateID)
	}
	s.render(w, r, "letter_print.html", map[string]interface{}{
		"Title":        tplName + " — " + citizenName,
		"HistoryID":    id,
		"TemplateName": tplName,
		"CitizenName":  citizenName,
		"LetterNumber": letterNumber,
		"ShowHeader":   showHeader,
		"BodyHTML":     template.HTML(docengine.SanitizeHTML(renderedHTML)),
		"BackURL":      backURL,
		"PaperCode":    paperCode,
		"PaperCSS":     paperCSS,
		"PaperWidth":   paperW,
		"PaperHeight":  paperH,
		"PaperMargin":  paperMargin,
	})
}

func (s *Server) handleHistoryDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var fname string
	if err := s.db.QueryRow(`SELECT filename FROM letter_history WHERE id = ?`, id).Scan(&fname); err == nil && fname != "" {
		safeRemoveFile(s.cfg.GeneratedDir, fname)
	}
	_, _ = s.db.Exec(`DELETE FROM letter_history WHERE id = ?`, id)
	setFlash(w, "success", "Riwayat cetak berhasil dihapus.")
	http.Redirect(w, r, "/templates/generate", http.StatusSeeOther)
}
