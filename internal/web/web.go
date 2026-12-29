// Package web содержит собранный фронтенд (HTML, JS, CSS), вшитый в бинарник
// директивой go:embed. Именно благодаря ему приложение распространяется одним файлом.
package web

import (
	"embed"
	"io/fs"
)

// dist — результат сборки фронтенда (папка web/dist, которую Vite кладёт сюда).
// Префикс all: включает файлы, имена которых начинаются с точки или подчёркивания.
//
//go:embed all:dist
var dist embed.FS

// Assets возвращает файлы фронтенда, где index.html лежит в корне.
func Assets() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		// fs.Sub не может завершиться ошибкой для встроенной файловой системы,
		// где каталог dist существует на этапе компиляции.
		panic(err)
	}
	return sub
}
