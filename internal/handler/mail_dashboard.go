package handler

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"arsip-surat/internal/model"
	"github.com/xuri/excelize/v2"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	var stats model.DashboardStats
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters`).Scan(&stats.IncomingTotal)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters WHERE status IN ('Baru','Didisposisikan')`).Scan(&stats.IncomingPending)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters`).Scan(&stats.OutgoingTotal)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM dispositions WHERE status IN ('Menunggu','Diproses')`).Scan(&stats.DispositionActive)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM citizens`).Scan(&stats.CitizenTotal)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM letter_templates WHERE is_active = 1`).Scan(&stats.TemplateActive)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM letter_history`).Scan(&stats.GeneratedTotal)

	var recentIn []model.IncomingLetter
	if rows, err := s.db.Query(
		`SELECT id, agenda_number, letter_number, received_date, sender, subject, urgency, status
		   FROM incoming_letters ORDER BY id DESC LIMIT 5`,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var l model.IncomingLetter
			if err := rows.Scan(&l.ID, &l.AgendaNumber, &l.LetterNumber, &l.ReceivedDate, &l.Sender, &l.Subject, &l.Urgency, &l.Status); err == nil {
				recentIn = append(recentIn, l)
			}
		}
	}

	var recentGen []model.LetterHistory
	if rows, err := s.db.Query(
		`SELECT id, template_name, citizen_name, letter_number, COALESCE(output_type,'docx'), created_at
		   FROM letter_history ORDER BY id DESC LIMIT 5`,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var h model.LetterHistory
			if err := rows.Scan(&h.ID, &h.TemplateName, &h.CitizenName, &h.LetterNumber, &h.OutputType, &h.CreatedAt); err == nil {
				recentGen = append(recentGen, h)
			}
		}
	}

	// Compute real 6-month incoming/outgoing trend for the dashboard chart.
	now := time.Now()
	shortMonths := []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	trend := make([]model.MonthlyPoint, 0, 6)
	maxVal := 1
	for i := 5; i >= 0; i-- {
		mTime := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -i, 0)
		prefix := mTime.Format("2006-01") + "-%"
		var inC, outC int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters WHERE received_date LIKE ?`, prefix).Scan(&inC)
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_date LIKE ?`, prefix).Scan(&outC)
		if inC > maxVal {
			maxVal = inC
		}
		if outC > maxVal {
			maxVal = outC
		}
		trend = append(trend, model.MonthlyPoint{
			Label:    shortMonths[mTime.Month()],
			Incoming: inC,
			Outgoing: outC,
		})
	}
	for i := range trend {
		if trend[i].Incoming > 0 {
			trend[i].InPct = (trend[i].Incoming * 100) / maxVal
			if trend[i].InPct < 10 {
				trend[i].InPct = 10
			}
		}
		if trend[i].Outgoing > 0 {
			trend[i].OutPct = (trend[i].Outgoing * 100) / maxVal
			if trend[i].OutPct < 10 {
				trend[i].OutPct = 10
			}
		}
	}

	s.render(w, r, "dashboard.html", map[string]interface{}{
		"Title":          "Ringkasan",
		"Stats":          stats,
		"RecentIncoming": recentIn,
		"RecentHistory":  recentGen,
		"MonthlyTrend":   trend,
	})
}

func (s *Server) nextAgendaNumber(t time.Time) string {
	mode := s.loadSettings().NumberingMode
	yearPrefix := fmt.Sprintf("%d-%%", t.Year())
	count := 0
	if mode == "global" {
		var inC, outC int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters WHERE received_date LIKE ?`, yearPrefix).Scan(&inC)
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM outgoing_letters WHERE letter_date LIKE ?`, yearPrefix).Scan(&outC)
		count = inC + outC
	} else {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM incoming_letters WHERE received_date LIKE ?`, yearPrefix).Scan(&count)
	}
	return fmt.Sprintf("SM/%d/%04d", t.Year(), count+1)
}

func (s *Server) handleIncomingList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))

	where := []string{"1=1"}
	args := []interface{}{}
	if q != "" {
		like := "%" + q + "%"
		where = append(where, "(agenda_number LIKE ? OR letter_number LIKE ? OR sender LIKE ? OR subject LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}

	rows, err := s.db.Query(
		`SELECT id, agenda_number, letter_number, letter_date, received_date, sender, subject, urgency, status, classification, notes, attachment, created_at
		   FROM incoming_letters
		  WHERE `+strings.Join(where, " AND ")+`
		  ORDER BY id DESC LIMIT 200`,
		args...,
	)
	var list []model.IncomingLetter
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var l model.IncomingLetter
			if err := rows.Scan(&l.ID, &l.AgendaNumber, &l.LetterNumber, &l.LetterDate, &l.ReceivedDate, &l.Sender, &l.Subject, &l.Urgency, &l.Status, &l.Classification, &l.Notes, &l.Attachment, &l.CreatedAt); err == nil {
				list = append(list, l)
			}
		}
	}

	s.render(w, r, "incoming.html", map[string]interface{}{
		"Title":           "Surat Masuk",
		"Letters":         list,
		"Classifications": s.listClassifications(),
		"Query":           q,
		"StatusFilter":    status,
		"Today":           time.Now().Format("2006-01-02"),
		"NextAgenda":      s.nextAgendaNumber(time.Now()),
	})
}

func (s *Server) handleIncomingSave(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	letterNumber := strings.TrimSpace(r.FormValue("letter_number"))
	letterDate := strings.TrimSpace(r.FormValue("letter_date"))
	receivedDate := strings.TrimSpace(r.FormValue("received_date"))
	sender := strings.TrimSpace(r.FormValue("sender"))
	subject := strings.TrimSpace(r.FormValue("subject"))
	urgency := strings.TrimSpace(r.FormValue("urgency"))
	status := strings.TrimSpace(r.FormValue("status"))
	classification := strings.TrimSpace(r.FormValue("classification"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	if letterNumber == "" || sender == "" || subject == "" {
		setFlash(w, "error", "Nomor surat, pengirim, dan perihal wajib diisi.")
		http.Redirect(w, r, "/surat-masuk", http.StatusSeeOther)
		return
	}
	if receivedDate == "" {
		receivedDate = time.Now().Format("2006-01-02")
	}
	if letterDate == "" {
		letterDate = receivedDate
	}
	if urgency == "" {
		urgency = "Biasa"
	}
	if status == "" {
		status = "Baru"
	}

	allowed := map[string]bool{".pdf": true, ".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
	var newAttachment string
	if file, header, err := r.FormFile("attachment"); err == nil {
		defer file.Close()
		saved, err := saveUploadedFile(file, header, s.cfg.IncomingDir, allowed, s.cfg.MaxUploadMB<<20)
		if err != nil {
			setFlash(w, "error", "Lampiran gagal: "+err.Error())
			http.Redirect(w, r, "/surat-masuk", http.StatusSeeOther)
			return
		}
		newAttachment = saved
	}

	if id == 0 {
		rt, err := time.Parse("2006-01-02", receivedDate)
		if err != nil {
			rt = time.Now()
		}
		agenda := strings.TrimSpace(r.FormValue("agenda_number"))
		if agenda == "" {
			agenda = s.nextAgendaNumber(rt)
		}
		user := getUser(r)
		_, err = s.db.Exec(
			`INSERT INTO incoming_letters (agenda_number, letter_number, letter_date, received_date, sender, subject, urgency, status, classification, notes, attachment, created_by)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			agenda, letterNumber, letterDate, receivedDate, sender, subject, urgency, status, classification, notes, newAttachment, user.ID,
		)
		if err != nil {
			if newAttachment != "" {
				safeRemoveFile(s.cfg.IncomingDir, newAttachment)
			}
			setFlash(w, "error", "Gagal mencatat surat masuk (nomor agenda mungkin sudah ada).")
			http.Redirect(w, r, "/surat-masuk", http.StatusSeeOther)
			return
		}
		setFlash(w, "success", "Surat masuk berhasil dicatat ("+agenda+").")
	} else {
		var oldAtt string
		_ = s.db.QueryRow(`SELECT attachment FROM incoming_letters WHERE id = ?`, id).Scan(&oldAtt)
		att := oldAtt
		if newAttachment != "" {
			att = newAttachment
		}
		_, err := s.db.Exec(
			`UPDATE incoming_letters
			    SET letter_number = ?, letter_date = ?, received_date = ?, sender = ?, subject = ?,
			        urgency = ?, status = ?, classification = ?, notes = ?, attachment = ?
			  WHERE id = ?`,
			letterNumber, letterDate, receivedDate, sender, subject, urgency, status, classification, notes, att, id,
		)
		if err != nil {
			setFlash(w, "error", "Gagal memperbarui surat masuk.")
			http.Redirect(w, r, "/surat-masuk", http.StatusSeeOther)
			return
		}
		if newAttachment != "" && oldAtt != "" {
			safeRemoveFile(s.cfg.IncomingDir, oldAtt)
		}
		setFlash(w, "success", "Surat masuk berhasil diperbarui.")
	}
	http.Redirect(w, r, "/surat-masuk", http.StatusSeeOther)
}

func (s *Server) handleIncomingDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var att string
	_ = s.db.QueryRow(`SELECT attachment FROM incoming_letters WHERE id = ?`, id).Scan(&att)
	safeRemoveFile(s.cfg.IncomingDir, att)
	_, _ = s.db.Exec(`DELETE FROM incoming_letters WHERE id = ?`, id)
	setFlash(w, "success", "Surat masuk berhasil dihapus.")
	http.Redirect(w, r, "/surat-masuk", http.StatusSeeOther)
}

func (s *Server) handleIncomingAttachment(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var att string
	if err := s.db.QueryRow(`SELECT attachment FROM incoming_letters WHERE id = ?`, id).Scan(&att); err != nil || att == "" {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(s.cfg.IncomingDir, filepath.Base(att))
	if !isPathInside(s.cfg.IncomingDir, target) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, target)
}

func (s *Server) handleDispositionsList(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	where := ""
	args := []interface{}{}
	if statusFilter != "" {
		where = " WHERE d.status = ? "
		args = append(args, statusFilter)
	}
	rows, err := s.db.Query(
		`SELECT d.id, d.incoming_letter_id, i.agenda_number, i.letter_number, i.subject, i.sender,
		        d.from_user, d.to_recipient, d.instruction, d.deadline, d.status, d.notes, d.created_at
		   FROM dispositions d
		   JOIN incoming_letters i ON i.id = d.incoming_letter_id`+where+`
		  ORDER BY d.id DESC LIMIT 200`,
		args...,
	)
	var list []model.Disposition
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var d model.Disposition
			if err := rows.Scan(&d.ID, &d.IncomingLetterID, &d.AgendaNumber, &d.LetterNumber, &d.LetterSubject, &d.Sender, &d.FromUser, &d.ToRecipient, &d.Instruction, &d.Deadline, &d.Status, &d.Notes, &d.CreatedAt); err == nil {
				list = append(list, d)
			}
		}
	}

	var incoming []model.IncomingLetter
	if iRows, err := s.db.Query(`SELECT id, agenda_number, letter_number, subject FROM incoming_letters ORDER BY id DESC LIMIT 100`); err == nil {
		defer iRows.Close()
		for iRows.Next() {
			var l model.IncomingLetter
			if err := iRows.Scan(&l.ID, &l.AgendaNumber, &l.LetterNumber, &l.Subject); err == nil {
				incoming = append(incoming, l)
			}
		}
	}

	s.render(w, r, "dispositions.html", map[string]interface{}{
		"Title":        "Disposisi Surat",
		"Dispositions": list,
		"Incoming":     incoming,
		"StatusFilter": statusFilter,
	})
}

func (s *Server) handleDispositionCreate(w http.ResponseWriter, r *http.Request) {
	incomingID := parseInt64(r.FormValue("incoming_letter_id"))
	toRecipient := strings.TrimSpace(r.FormValue("to_recipient"))
	instruction := strings.TrimSpace(r.FormValue("instruction"))
	deadline := strings.TrimSpace(r.FormValue("deadline"))
	notes := strings.TrimSpace(r.FormValue("notes"))
	user := getUser(r)

	if incomingID == 0 || toRecipient == "" || instruction == "" {
		setFlash(w, "error", "Surat masuk, tujuan disposisi, dan instruksi wajib diisi.")
		http.Redirect(w, r, "/disposisi", http.StatusSeeOther)
		return
	}
	_, err := s.db.Exec(
		`INSERT INTO dispositions (incoming_letter_id, from_user, to_recipient, instruction, deadline, status, notes)
		 VALUES (?, ?, ?, ?, ?, 'Menunggu', ?)`,
		incomingID, user.FullName, toRecipient, instruction, deadline, notes,
	)
	if err != nil {
		setFlash(w, "error", "Gagal menyimpan disposisi.")
		http.Redirect(w, r, "/disposisi", http.StatusSeeOther)
		return
	}
	_, _ = s.db.Exec(`UPDATE incoming_letters SET status = 'Didisposisikan' WHERE id = ?`, incomingID)
	setFlash(w, "success", "Disposisi surat berhasil dibuat.")
	http.Redirect(w, r, "/disposisi", http.StatusSeeOther)
}

func (s *Server) handleDispositionStatus(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	status := strings.TrimSpace(r.FormValue("status"))
	if status != "Menunggu" && status != "Diproses" && status != "Selesai" {
		status = "Diproses"
	}
	_, _ = s.db.Exec(`UPDATE dispositions SET status = ? WHERE id = ?`, status, id)
	if status == "Selesai" {
		var incomingID int64
		if err := s.db.QueryRow(`SELECT incoming_letter_id FROM dispositions WHERE id = ?`, id).Scan(&incomingID); err == nil {
			_, _ = s.db.Exec(`UPDATE incoming_letters SET status = 'Selesai' WHERE id = ?`, incomingID)
		}
	}
	setFlash(w, "success", "Status disposisi diperbarui.")
	http.Redirect(w, r, "/disposisi", http.StatusSeeOther)
}

func (s *Server) handleDispositionDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	_, _ = s.db.Exec(`DELETE FROM dispositions WHERE id = ?`, id)
	setFlash(w, "success", "Disposisi dihapus.")
	http.Redirect(w, r, "/disposisi", http.StatusSeeOther)
}

func (s *Server) handleDispositionPrint(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var d model.Disposition
	var letterDate, receivedDate, urgency string
	err := s.db.QueryRow(
		`SELECT d.id, d.incoming_letter_id, i.agenda_number, i.letter_number, i.subject, i.sender,
		        i.letter_date, i.received_date, i.urgency,
		        d.from_user, d.to_recipient, d.instruction, d.deadline, d.status, d.notes, d.created_at
		   FROM dispositions d
		   JOIN incoming_letters i ON i.id = d.incoming_letter_id
		  WHERE d.id = ?`,
		id,
	).Scan(&d.ID, &d.IncomingLetterID, &d.AgendaNumber, &d.LetterNumber, &d.LetterSubject, &d.Sender,
		&letterDate, &receivedDate, &urgency,
		&d.FromUser, &d.ToRecipient, &d.Instruction, &d.Deadline, &d.Status, &d.Notes, &d.CreatedAt)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	paperCode, paperCSS, _, _, paperMargin := resolvePaperSize(r.URL.Query().Get("paper"), s.loadSettings().DefaultPaperSize)
	s.render(w, r, "disposition_print.html", map[string]interface{}{
		"Title":        "Lembar Disposisi",
		"Disposition":  d,
		"LetterDate":   letterDate,
		"ReceivedDate": receivedDate,
		"Urgency":      urgency,
		"PaperCode":    paperCode,
		"PaperCSS":     paperCSS,
		"PaperMargin":  paperMargin,
	})
}

func (s *Server) handleOutgoingList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	where := []string{"1=1"}
	args := []interface{}{}
	if q != "" {
		like := "%" + q + "%"
		where = append(where, "(o.letter_number LIKE ? OR o.recipient LIKE ? OR o.subject LIKE ?)")
		args = append(args, like, like, like)
	}
	rows, err := s.db.Query(
		`SELECT o.id, o.letter_number, o.letter_date, o.recipient, o.subject, o.classification,
		        o.status, o.notes, o.attachment, COALESCE(o.template_id,0), COALESCE(o.citizen_id,0),
		        COALESCE(c.full_name,''), o.created_at
		   FROM outgoing_letters o
		   LEFT JOIN citizens c ON c.id = o.citizen_id
		  WHERE `+strings.Join(where, " AND ")+`
		  ORDER BY o.id DESC LIMIT 200`,
		args...,
	)
	var list []model.OutgoingLetter
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var l model.OutgoingLetter
			if err := rows.Scan(&l.ID, &l.LetterNumber, &l.LetterDate, &l.Recipient, &l.Subject, &l.Classification, &l.Status, &l.Notes, &l.Attachment, &l.TemplateID, &l.CitizenID, &l.CitizenName, &l.CreatedAt); err == nil {
				list = append(list, l)
			}
		}
	}

	s.render(w, r, "outgoing.html", map[string]interface{}{
		"Title":           "Surat Keluar",
		"Letters":         list,
		"Classifications": s.listClassifications(),
		"Query":           q,
		"Today":           time.Now().Format("2006-01-02"),
		"NextNumber":      s.nextOutgoingNumber("{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}", "470", time.Now()),
	})
}

func (s *Server) handleOutgoingSave(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	letterNumber := strings.TrimSpace(r.FormValue("letter_number"))
	letterDate := strings.TrimSpace(r.FormValue("letter_date"))
	recipient := strings.TrimSpace(r.FormValue("recipient"))
	subject := strings.TrimSpace(r.FormValue("subject"))
	classification := strings.TrimSpace(r.FormValue("classification"))
	status := strings.TrimSpace(r.FormValue("status"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	if recipient == "" || subject == "" {
		setFlash(w, "error", "Tujuan dan perihal surat wajib diisi.")
		http.Redirect(w, r, "/surat-keluar", http.StatusSeeOther)
		return
	}
	if letterDate == "" {
		letterDate = time.Now().Format("2006-01-02")
	}
	if status == "" {
		status = "Diterbitkan"
	}

	allowed := map[string]bool{".pdf": true, ".jpg": true, ".jpeg": true, ".png": true, ".docx": true}
	var newAttachment string
	if file, header, err := r.FormFile("attachment"); err == nil {
		defer file.Close()
		saved, err := saveUploadedFile(file, header, s.cfg.OutgoingDir, allowed, s.cfg.MaxUploadMB<<20)
		if err != nil {
			setFlash(w, "error", "Lampiran gagal: "+err.Error())
			http.Redirect(w, r, "/surat-keluar", http.StatusSeeOther)
			return
		}
		newAttachment = saved
	}

	if id == 0 {
		if letterNumber == "" {
			lt, err := time.Parse("2006-01-02", letterDate)
			if err != nil {
				lt = time.Now()
			}
			letterNumber = s.nextOutgoingNumber("{{kode}}/{{urut}}/{{bulan_romawi}}/{{tahun}}", classification, lt)
		}
		user := getUser(r)
		_, err := s.db.Exec(
			`INSERT INTO outgoing_letters (letter_number, letter_date, recipient, subject, classification, status, notes, attachment, created_by)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			letterNumber, letterDate, recipient, subject, classification, status, notes, newAttachment, user.ID,
		)
		if err != nil {
			if newAttachment != "" {
				safeRemoveFile(s.cfg.OutgoingDir, newAttachment)
			}
			setFlash(w, "error", "Gagal mencatat surat keluar (nomor surat mungkin sudah ada).")
			http.Redirect(w, r, "/surat-keluar", http.StatusSeeOther)
			return
		}
		setFlash(w, "success", "Surat keluar berhasil dicatat ("+letterNumber+").")
	} else {
		var oldAtt string
		_ = s.db.QueryRow(`SELECT attachment FROM outgoing_letters WHERE id = ?`, id).Scan(&oldAtt)
		att := oldAtt
		if newAttachment != "" {
			att = newAttachment
		}
		_, err := s.db.Exec(
			`UPDATE outgoing_letters SET letter_number = ?, letter_date = ?, recipient = ?, subject = ?, classification = ?, status = ?, notes = ?, attachment = ? WHERE id = ?`,
			letterNumber, letterDate, recipient, subject, classification, status, notes, att, id,
		)
		if err != nil {
			setFlash(w, "error", "Gagal memperbarui surat keluar.")
			http.Redirect(w, r, "/surat-keluar", http.StatusSeeOther)
			return
		}
		if newAttachment != "" && oldAtt != "" {
			safeRemoveFile(s.cfg.OutgoingDir, oldAtt)
		}
		setFlash(w, "success", "Surat keluar diperbarui.")
	}
	http.Redirect(w, r, "/surat-keluar", http.StatusSeeOther)
}

func (s *Server) handleOutgoingDelete(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var att string
	_ = s.db.QueryRow(`SELECT attachment FROM outgoing_letters WHERE id = ?`, id).Scan(&att)
	safeRemoveFile(s.cfg.OutgoingDir, att)
	_, _ = s.db.Exec(`DELETE FROM outgoing_letters WHERE id = ?`, id)
	setFlash(w, "success", "Surat keluar dihapus.")
	http.Redirect(w, r, "/surat-keluar", http.StatusSeeOther)
}

func (s *Server) handleOutgoingAttachment(w http.ResponseWriter, r *http.Request) {
	id := parseInt64(r.PathValue("id"))
	var att string
	if err := s.db.QueryRow(`SELECT attachment FROM outgoing_letters WHERE id = ?`, id).Scan(&att); err != nil || att == "" {
		http.NotFound(w, r)
		return
	}
	target := filepath.Join(s.cfg.OutgoingDir, filepath.Base(att))
	if !isPathInside(s.cfg.OutgoingDir, target) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, target)
}

func (s *Server) queryAgenda(kind, from, to string) ([]model.IncomingLetter, []model.OutgoingLetter) {
	var inList []model.IncomingLetter
	var outList []model.OutgoingLetter

	if kind == "" || kind == "all" || kind == "masuk" {
		where := []string{"1=1"}
		args := []interface{}{}
		if from != "" {
			where = append(where, "received_date >= ?")
			args = append(args, from)
		}
		if to != "" {
			where = append(where, "received_date <= ?")
			args = append(args, to)
		}
		if rows, err := s.db.Query(
			`SELECT id, agenda_number, letter_number, letter_date, received_date, sender, subject, urgency, status, classification
			   FROM incoming_letters WHERE `+strings.Join(where, " AND ")+` ORDER BY received_date DESC, id DESC`,
			args...,
		); err == nil {
			defer rows.Close()
			for rows.Next() {
				var l model.IncomingLetter
				if err := rows.Scan(&l.ID, &l.AgendaNumber, &l.LetterNumber, &l.LetterDate, &l.ReceivedDate, &l.Sender, &l.Subject, &l.Urgency, &l.Status, &l.Classification); err == nil {
					inList = append(inList, l)
				}
			}
		}
	}

	if kind == "" || kind == "all" || kind == "keluar" {
		where := []string{"1=1"}
		args := []interface{}{}
		if from != "" {
			where = append(where, "letter_date >= ?")
			args = append(args, from)
		}
		if to != "" {
			where = append(where, "letter_date <= ?")
			args = append(args, to)
		}
		if rows, err := s.db.Query(
			`SELECT id, letter_number, letter_date, recipient, subject, classification, status
			   FROM outgoing_letters WHERE `+strings.Join(where, " AND ")+` ORDER BY letter_date DESC, id DESC`,
			args...,
		); err == nil {
			defer rows.Close()
			for rows.Next() {
				var l model.OutgoingLetter
				if err := rows.Scan(&l.ID, &l.LetterNumber, &l.LetterDate, &l.Recipient, &l.Subject, &l.Classification, &l.Status); err == nil {
					outList = append(outList, l)
				}
			}
		}
	}

	return inList, outList
}

func (s *Server) handleAgendaPage(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("jenis"))
	if kind == "" {
		kind = "all"
	}
	from := strings.TrimSpace(r.URL.Query().Get("dari"))
	to := strings.TrimSpace(r.URL.Query().Get("sampai"))
	inList, outList := s.queryAgenda(kind, from, to)

	s.render(w, r, "agenda.html", map[string]interface{}{
		"Title":    "Buku Agenda & Laporan",
		"Kind":     kind,
		"From":     from,
		"To":       to,
		"Incoming": inList,
		"Outgoing": outList,
	})
}

func (s *Server) handleAgendaPrint(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("jenis"))
	if kind == "" {
		kind = "all"
	}
	from := strings.TrimSpace(r.URL.Query().Get("dari"))
	to := strings.TrimSpace(r.URL.Query().Get("sampai"))
	inList, outList := s.queryAgenda(kind, from, to)

	paperCode, paperCSS, _, _, paperMargin := resolvePaperSize(r.URL.Query().Get("paper"), s.loadSettings().DefaultPaperSize)
	s.render(w, r, "agenda_print.html", map[string]interface{}{
		"Title":       "Cetak Buku Agenda",
		"Kind":        kind,
		"From":        from,
		"To":          to,
		"Incoming":    inList,
		"Outgoing":    outList,
		"PaperCode":   paperCode,
		"PaperCSS":    paperCSS,
		"PaperMargin": paperMargin,
	})
}

func (s *Server) handleAgendaExport(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("jenis"))
	if kind == "" {
		kind = "all"
	}
	from := strings.TrimSpace(r.URL.Query().Get("dari"))
	to := strings.TrimSpace(r.URL.Query().Get("sampai"))
	inList, outList := s.queryAgenda(kind, from, to)

	f := excelize.NewFile()
	defer f.Close()

	if kind == "all" || kind == "masuk" {
		sName := "Surat Masuk"
		f.SetSheetName(f.GetSheetName(0), sName)
		headers := []string{"No Agenda", "Nomor Surat", "Tgl Surat", "Tgl Terima", "Pengirim", "Perihal", "Sifat", "Status", "Klasifikasi"}
		for i, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(sName, cell, h)
		}
		for idx, l := range inList {
			vals := []string{l.AgendaNumber, l.LetterNumber, l.LetterDate, l.ReceivedDate, l.Sender, l.Subject, l.Urgency, l.Status, l.Classification}
			for i, v := range vals {
				cell, _ := excelize.CoordinatesToCellName(i+1, idx+2)
				_ = f.SetCellValue(sName, cell, sanitizeExcelCell(v))
			}
		}
	}

	if kind == "all" || kind == "keluar" {
		sName := "Surat Keluar"
		if kind == "keluar" {
			f.SetSheetName(f.GetSheetName(0), sName)
		} else {
			_, _ = f.NewSheet(sName)
		}
		headers := []string{"Nomor Surat", "Tanggal", "Tujuan", "Perihal", "Klasifikasi", "Status"}
		for i, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(sName, cell, h)
		}
		for idx, l := range outList {
			vals := []string{l.LetterNumber, l.LetterDate, l.Recipient, l.Subject, l.Classification, l.Status}
			for i, v := range vals {
				cell, _ := excelize.CoordinatesToCellName(i+1, idx+2)
				_ = f.SetCellValue(sName, cell, sanitizeExcelCell(v))
			}
		}
	}

	fname := fmt.Sprintf("buku-agenda-%s.xlsx", time.Now().Format("20060102"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fname+`"`)
	_ = f.Write(w)
}
