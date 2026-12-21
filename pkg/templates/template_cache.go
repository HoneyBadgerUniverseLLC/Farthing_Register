// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package templates

import (
	"fmt"
	"html/template"
	"path/filepath"
	"sync"
)

const templateBasePath = "templates"
const templateFileExtension = "tmpl"

var (
	templateCache      = make(map[KnownTemplate]*CachedTemplate)
	templateCacheMutex sync.RWMutex
)

// CachedTemplate represents a cached template
type CachedTemplate struct {
	templateName    KnownTemplate
	templateContent *template.Template
}

// GetTemplate returns a cached template instance according to the template name
func GetTemplate(templateName KnownTemplate) (*template.Template, error) {
	fullPath := filepath.Join(templateBasePath, fmt.Sprintf("%s.%s", templateName, templateFileExtension))

	templateCacheMutex.RLock()
	cachedTemplate, exists := templateCache[templateName]
	templateCacheMutex.RUnlock()

	if exists {
		return cachedTemplate.templateContent, nil
	}

	tmpl, err := template.ParseFiles(fullPath)

	if err != nil {
		return nil, err
	}

	templateCacheMutex.Lock()
	templateCache[templateName] = &CachedTemplate{
		templateName:    templateName,
		templateContent: tmpl,
	}
	templateCacheMutex.Unlock()

	return tmpl, err
}
