(function () {
  // Light / Dark theme toggle (persisted in localStorage)
  const themeBtn = document.getElementById('themeToggle');
  const themeIcon = document.getElementById('themeToggleIcon');
  const themeLabel = document.getElementById('themeToggleLabel');
  const syncThemeUI = () => {
    const dark = document.documentElement.getAttribute('data-theme') === 'dark';
    if (themeBtn) themeBtn.setAttribute('aria-checked', dark ? 'true' : 'false');
    if (themeIcon) themeIcon.className = dark ? 'ph ph-moon' : 'ph ph-sun';
    if (themeLabel) themeLabel.textContent = dark ? 'Gelap' : 'Terang';
  };
  syncThemeUI();
  if (themeBtn) {
    themeBtn.addEventListener('click', () => {
      const next = document.documentElement.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
      if (next === 'dark') document.documentElement.setAttribute('data-theme', 'dark');
      else document.documentElement.removeAttribute('data-theme');
      try { localStorage.setItem('arsip_theme', next); } catch (_) {}
      syncThemeUI();
    });
  }

  // Mobile sidebar toggle
  const sidebar = document.getElementById('sidebar');
  const toggleBtn = document.getElementById('menuToggle');
  if (toggleBtn && sidebar) {
    toggleBtn.addEventListener('click', () => sidebar.classList.toggle('open'));
    document.addEventListener('click', (e) => {
      if (sidebar.classList.contains('open') && !sidebar.contains(e.target) && !toggleBtn.contains(e.target)) {
        sidebar.classList.remove('open');
      }
    });
  }

  // Native <dialog> open/close helpers
  document.addEventListener('click', (e) => {
    const opener = e.target.closest('[data-open-modal]');
    if (opener) {
      const dlg = document.getElementById(opener.getAttribute('data-open-modal'));
      if (dlg && typeof dlg.showModal === 'function') dlg.showModal();
      return;
    }
    const closer = e.target.closest('[data-close-modal]');
    if (closer) {
      const dlg = closer.closest('dialog');
      if (dlg) dlg.close();
      return;
    }
    const copyBtn = e.target.closest('[data-copy]');
    if (copyBtn) {
      const text = copyBtn.getAttribute('data-copy');
      if (navigator.clipboard && text) {
        navigator.clipboard.writeText(text).then(() => {
          const prev = copyBtn.textContent;
          copyBtn.textContent = 'Disalin';
          setTimeout(() => { copyBtn.textContent = prev; }, 1200);
        });
      }
    }
  });

  // Citizen autocomplete picker for letter generator
  const pickerInput = document.getElementById('citizenSearchInput');
  const pickerResults = document.getElementById('citizenPickerResults');
  const citizenIdField = document.getElementById('citizenIdField');
  const selectedCitizenBox = document.getElementById('selectedCitizenBox');
  let timer = null;

  if (pickerInput && pickerResults && citizenIdField) {
    const search = (q) => {
      fetch('/warga/api/search?q=' + encodeURIComponent(q))
        .then((r) => r.json())
        .then((items) => {
          pickerResults.innerHTML = '';
          if (!items || items.length === 0) {
            const empty = document.createElement('div');
            empty.className = 'picker-item';
            empty.textContent = 'Warga tidak ditemukan';
            pickerResults.appendChild(empty);
          } else {
            items.forEach((it) => {
              const row = document.createElement('div');
              row.className = 'picker-item';
              const title = document.createElement('div');
              title.className = 'picker-item-title';
              title.textContent = it.name + ' (' + it.nik + ')';
              const sub = document.createElement('div');
              sub.className = 'picker-item-sub';
              sub.textContent = it.address || '-';
              row.appendChild(title);
              row.appendChild(sub);
              row.addEventListener('click', () => {
                citizenIdField.value = it.id;
                pickerInput.value = it.name + ' — ' + it.nik;
                if (selectedCitizenBox) {
                  selectedCitizenBox.textContent = 'Dipilih: ' + it.name + ' | NIK ' + it.nik + (it.address ? ' | ' + it.address : '');
                }
                pickerResults.classList.remove('open');
              });
              pickerResults.appendChild(row);
            });
          }
          pickerResults.classList.add('open');
        })
        .catch(() => {});
    };

    pickerInput.addEventListener('input', () => {
      clearTimeout(timer);
      const q = pickerInput.value.trim();
      if (q.length < 1) {
        citizenIdField.value = '';
        pickerResults.classList.remove('open');
        return;
      }
      timer = setTimeout(() => search(q), 200);
    });

    pickerInput.addEventListener('focus', () => {
      if (pickerInput.value.trim().length > 0 && pickerResults.children.length > 0) {
        pickerResults.classList.add('open');
      }
    });

    document.addEventListener('click', (e) => {
      if (!pickerResults.contains(e.target) && e.target !== pickerInput) {
        pickerResults.classList.remove('open');
      }
    });
  }

  // Signer mode toggle (Kepala Desa / a.n. / u.b.) + official preset picker
  const signerMode = document.getElementById('signerModeSelect');
  const signerCustom = document.getElementById('signerCustomFields');
  const signerOfficial = document.getElementById('signerOfficialSelect');
  const signerTitle = document.getElementById('signerTitleInput');
  const signerName = document.getElementById('signerNameInput');
  const signerNip = document.getElementById('signerNipInput');
  if (signerMode && signerCustom) {
    const syncSigner = () => {
      signerCustom.style.display = (signerMode.value === 'an' || signerMode.value === 'ub' || (signerOfficial && signerOfficial.value)) ? 'grid' : 'none';
    };
    signerMode.addEventListener('change', syncSigner);
    if (signerOfficial) {
      signerOfficial.addEventListener('change', () => {
        const opt = signerOfficial.options[signerOfficial.selectedIndex];
        if (opt && opt.value) {
          if (signerName) signerName.value = opt.getAttribute('data-name') || '';
          if (signerTitle) signerTitle.value = opt.getAttribute('data-title') || '';
          if (signerNip) signerNip.value = opt.getAttribute('data-nip') || '';
        }
        syncSigner();
      });
    }
    syncSigner();
  }

  // Generic modal edit helpers for Incoming, Outgoing, and Word Templates
  const wireEditModal = (attr, modalId, formId, actionPrefix, mapFields) => {
    document.addEventListener('click', (e) => {
      const btn = e.target.closest('[' + attr + ']');
      if (!btn) return;
      const dlg = document.getElementById(modalId);
      const form = document.getElementById(formId);
      if (!dlg || !form) return;
      try {
        const d = JSON.parse(btn.getAttribute(attr));
        form.action = actionPrefix + d.ID + '/update';
        const set = (name, val) => {
          const el = form.querySelector('[name="' + name + '"]');
          if (el) el.value = val || '';
        };
        mapFields(d, set);
        dlg.showModal();
      } catch (_) {}
    });
  };

  wireEditModal('data-edit-incoming', 'modalIncomingEdit', 'formIncomingEdit', '/surat-masuk/', (d, set) => {
    set('letter_number', d.LetterNumber);
    set('letter_date', d.LetterDate);
    set('received_date', d.ReceivedDate);
    set('sender', d.Sender);
    set('subject', d.Subject);
    set('urgency', d.Urgency);
    set('status', d.Status);
    set('classification', d.Classification);
    set('notes', d.Notes);
  });

  wireEditModal('data-edit-outgoing', 'modalOutgoingEdit', 'formOutgoingEdit', '/surat-keluar/', (d, set) => {
    set('letter_number', d.LetterNumber);
    set('letter_date', d.LetterDate);
    set('recipient', d.Recipient);
    set('subject', d.Subject);
    set('classification', d.Classification);
    set('status', d.Status);
    set('notes', d.Notes);
  });

  wireEditModal('data-edit-word', 'modalWordEdit', 'formWordEdit', '/templates/', (d, set) => {
    set('code', d.Code);
    set('name', d.Name);
    set('category', d.Category);
    set('classification_code', d.ClassificationCode);
    set('number_format', d.NumberFormat);
    set('description', d.Description);
  });

  // Edit citizen modal population
  document.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-edit-citizen]');
    if (!btn) return;
    const dlg = document.getElementById('modalCitizenEdit');
    const form = document.getElementById('formCitizenEdit');
    if (!dlg || !form) return;
    try {
      const data = JSON.parse(btn.getAttribute('data-edit-citizen'));
      form.action = '/warga/' + data.id + '/update';
      const set = (name, val) => {
        const el = form.querySelector('[name="' + name + '"]');
        if (el) el.value = val || '';
      };
      Object.keys(data).forEach((k) => {
        if (k === 'custom' && data.custom) {
          Object.keys(data.custom).forEach((ck) => set('custom_' + ck, data.custom[ck]));
        } else {
          set(k, data[k]);
        }
      });
      dlg.showModal();
    } catch (_) {}
  });
})();
