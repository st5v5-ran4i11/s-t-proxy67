package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/config"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/core"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/platform"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/progress"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/singbox"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/logger"
	webview "github.com/webview/webview_go"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

const indexHTML = `
<!DOCTYPE html>
<html>
<head>
	<meta charset="utf-8">

	<style>
		body {
			background-color: #202020;
			color: #FFFFFF;
			font-family: 'Segoe UI', Tahoma, Geneva, Verdana, sans-serif;
			margin: 0;
			padding: 10px;
			min-width: 410px;
			box-sizing: border-box;
			user-select: none;
		}

		.title {
			font-size: 16px;
			font-weight: 600;
			text-align: center;
			margin-bottom: 10px;
		}

		.radio-group {
			display: flex;
			justify-content: space-around;
			background-color: #1A1A1A;
			border: 1px solid #2F2F2F;
			border-radius: 6px;
			padding: 8px;
			margin-bottom: 15px;
		}

		.radio-item {
			display: flex;
			align-items: center;
			font-size: 13px;
			cursor: pointer;
		}

		.radio-item input {
			accent-color: #60CDFF;
			margin-right: 6px;
			cursor: pointer;
		}

		.form-row {
			display: flex;
			align-items: center;
			justify-content: space-between;
			margin-bottom: 10px;
			height: 35px;
		}

		.form-row label {
			font-size: 13px;
			color: #FFFFFF;
		}

		.form-row input[type="number"] {
			background-color: #202020;
			color: #FFFFFF;
			border: 1.5px solid #2F2F2F;
			border-radius: 4px;
			padding: 4px 8px;
			width: 80px;
			text-align: center;
			font-size: 13.5px;
		}

		.share-row {
			background-color: #1A1A1A;
			border: 1px solid #2F2F2F;
			border-radius: 6px;
			padding: 10px;
			margin-top: 5px;
			margin-bottom: 15px;
			display: flex;
			align-items: center;
			cursor: pointer;
			font-size: 13px;
		}

		.share-row input {
			accent-color: #60CDFF;
			margin-right: 10px;
			transform: scale(1.1);
			cursor: pointer;
		}

		.section-label {
			font-size: 13px;
			color: #A0A0A0;
			margin: 12px 0 8px 0;
			font-weight: 500;
		}

		.grid-services {
			display: grid;
			grid-template-columns: 1fr 1fr;
			gap: 10px;
			margin-bottom: 15px;
			background-color: #1A1A1A;
			border: 1px solid #2F2F2F;
			border-radius: 6px;
			padding: 10px;
			min-height: 50px;
		}

		.checkbox-item {
			display: flex;
			align-items: center;
			font-size: 13px;
			cursor: pointer;
		}

		.checkbox-item input {
			accent-color: #60CDFF;
			margin-right: 8px;
			transform: scale(1.1);
			cursor: pointer;
		}

		.start-btn {
			background-color: #60CDFF;
			color: #000000;
			border: none;
			border-radius: 4px;
			width: 100%;
			height: 40px;
			font-size: 14px;
			font-weight: bold;
			cursor: pointer;
			margin-bottom: 15px;
			transition: background-color 0.2s;
		}

		.start-btn:disabled {
			background-color: #2F2F2F;
			color: #A0A0A0;
			cursor: not-allowed;
		}

		.stage-box {
			margin-bottom: 12px;
		}

		.stage-label {
			font-size: 12.5px;
			color: #A0A0A0;
			margin-bottom: 4px;
			display: flex;
			justify-content: space-between;
			align-items: flex-start;
			gap: 8px;
			flex-wrap: wrap;
		}

		/* Поле подсчёта стадий: многострочный блок (сервисы deep) */
		.stage-info {
			white-space: pre-line;
			text-align: right;
			line-height: 1.5;
		}

		.progress-track {
			background-color: #2F2F2F;
			border-radius: 3px;
			width: 100%;
			height: 5px;
			overflow: hidden;
		}

		.progress-bar {
			background-color: #60CDFF;
			width: 0%;
			height: 100%;
			transition: width 0.1s linear;
			position: relative;
			overflow: hidden;
		}

		/*
		 * Unknown total: не показываем ложные 55% заполнения.
		 * Полоса остаётся пустой, а по ней проходит только тонкий
		 * индикатор активности. Когда Total станет известен, JS
		 * автоматически переключит её на обычный процент.
		 */
		.progress-bar.unknown {
			width: 100%;
			background: transparent;
			animation: none;
		}

		.progress-bar.unknown::after {
			content: '';
			position: absolute;
			top: 0;
			left: -22%;
			width: 22%;
			height: 100%;
			background: rgba(96,205,255,0.95);
			filter: blur(0.5px);
			will-change: transform;
			animation: progress-sweep 1.2s ease-in-out infinite;
		}
		.progress-bar.unknown.paused::after { animation: none; display: none; }

		@keyframes progress-pulse {
			0%, 100% { opacity: 0.55; }
			50% { opacity: 1; }
		}

		@keyframes progress-sweep {
			0% { transform: translateX(0); }
			100% { transform: translateX(560%); }
		}

		.progress-bar.done {
			background-color: #28a745;
		}

		/* Сворачиваемые панели (стрелка) */
		.panel-header {
			display: flex;
			align-items: center;
			cursor: pointer;
			user-select: none;
			font-size: 13px;
			color: #A0A0A0;
			margin: 10px 0 8px 0;
			font-weight: 500;
		}

		.panel-arrow {
			display: inline-block;
			width: 0;
			height: 0;
			border-left: 6px solid #60CDFF;
			border-top: 5px solid transparent;
			border-bottom: 5px solid transparent;
			margin-right: 8px;
			transition: transform 0.15s;
		}

		.panel-header.open .panel-arrow {
			transform: rotate(90deg);
		}

		.panel-body.collapsed {
			display: none;
		}

		/* Общий прогрессбар */
		.overall-track {
			height: 16px;
			margin: 10px 0 4px 0;
		}

		.eta-row {
			font-size: 12px;
			color: #A0A0A0;
			margin-bottom: 8px;
			display: flex;
			justify-content: space-between;
		}

		.eta-row .overall-label {
			font-weight: 600;
			color: #FFFFFF;
			font-size: 13px;
		}

		/* Вкладки-«ярлыки папок»: выступают над синей рамкой карточки,
		   распределены по всей ширине; крайние ярлыки смыкаются с рамкой */
		.tab-bar {
			display: flex;
			position: relative;
			top: -33px;
			height: 28px;
			margin: 0 -1.5px;
		}

		.tab {
			box-sizing: border-box;
			flex: 1 1 0;
			min-width: 0;
			height: 28px;
			padding: 5px 6px;
			font-size: 11px;
			font-weight: 600;
			color: #A0A0A0;
			cursor: pointer;
			user-select: none;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
			border: 1.5px solid #2F2F2F;
			border-bottom: none;
			background: #2A2A2A;
		}

		.tab:first-child {
			margin-left: -1.5px;
		}

		.tab:last-child {
			margin-right: -1.5px;
		}

		.tab + .tab {
			margin-left: -1.5px;
		}

		.tab:hover {
			color: #FFFFFF;
		}

		.tab.active {
			color: #60CDFF;
			background: #202020;
			border-color: #60CDFF;
			border-bottom: 1.5px solid #202020;
			height: 29px;
			margin-bottom: -1px;
		}

		.tab-pane {
			display: none;
		}

		.tab-pane.active {
			display: block;
		}

		/* Блок настроек в виде папки: синяя окантовка, ярлыки-вкладки сверху.
		   margin-top 18px — смещает карточку вниз, не закрывая шапку */
		.folder-card {
			position: relative;
			border: 1.5px solid #60CDFF;
			border-radius: 8px;
			padding: 12px;
			margin: 18px 0 0 0;
		}

		/* Разворачиваемые подсказки под каждым пунктом настроек */
		.hint {
			margin: -6px 0 10px 0;
		}

		.hint summary {
			font-size: 11px;
			color: #64748B;
			cursor: pointer;
			user-select: none;
			list-style: none;
		}

		.hint summary::before {
			content: "ℹ ";
		}

		.hint summary::-webkit-details-marker {
			display: none;
		}

		.hint summary:hover {
			color: #94a3b8;
		}

		.hint[open] summary {
			color: #94a3b8;
		}

		.hint-body {
			font-size: 11px;
			color: #94a3b8;
			line-height: 1.45;
			margin-top: 4px;
			background: #1A1A1A;
			border: 1px solid #2F2F2F;
			border-radius: 4px;
			padding: 7px 9px;
		}

		/* Вкладка «Обновление» — в едином стиле остальных панелей */
		.upd-block {
			background-color: #1A1A1A;
			border: 1px solid #2F2F2F;
			border-radius: 6px;
			padding: 10px;
			margin-bottom: 15px;
		}

		.ver-row {
			display: flex;
			align-items: center;
			justify-content: space-between;
			font-size: 13px;
			color: #FFFFFF;
			padding: 3px 0;
		}

		.ver-row + .ver-row {
			margin-top: 6px;
		}

		.ver-value {
			font-family: monospace;
			font-size: 13px;
			color: #f8fafc;
		}

		.upd-btn {
			background-color: #60CDFF;
			color: #000000;
			border: none;
			border-radius: 4px;
			width: 100%;
			height: 38px;
			font-size: 13px;
			font-weight: bold;
			cursor: pointer;
		}

		.upd-btn:disabled {
			background-color: #2F2F2F;
			color: #A0A0A0;
			cursor: not-allowed;
		}

		.upd-status {
			font-size: 13px;
			margin-top: 8px;
			color: #A0A0A0;
			min-height: 16px;
			text-align: center;
		}
	</style>
</head>

<body>

	<div class="title">Параметры Конвейера VPN</div>

	<div class="panel-header open" id="settingsHeader" onclick="togglePanel('settingsHeader','settingsBody')">
		<span class="panel-arrow"></span>НАСТРОЙКИ КОНВЕЙЕРА
	</div>
	<div class="folder-card">
		<div class="panel-body" id="settingsBody">
		<div class="tab-bar">
			<div class="tab active" data-tab="tPipeline" onclick="switchTab(this)">КОНВЕЙЕР</div>
			<div class="tab" data-tab="tMode" onclick="switchTab(this)">РЕЖИМ</div>
			<div class="tab" data-tab="tServices" onclick="switchTab(this)">СЕРВИСЫ</div>
			<div class="tab" data-tab="tServer" onclick="switchTab(this)">СЕРВЕР</div>
			<div class="tab" data-tab="tAWG" onclick="switchTab(this)">AWG/WARP</div>
			<div class="tab" data-tab="tUpdate" onclick="switchTab(this)">ОБНОВЛЕНИЕ</div>
		</div>

		<div class="tab-pane active" id="tPipeline">
			<div class="form-row">
				<label>Воркеры Fetcher (скачивание):</label>
				<input type="number" id="fetcherWorkers">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Потоки, параллельно скачивающие списки источников (по одному на источник, дедупликация внутри). Больше — быстрее сборка, но выше нагрузка на CPU и сеть. Оптимально: 5–16 (в конфиге home: 7, mobile: 5).</div>
			</details>

			<div class="form-row">
				<label>Воркеры TCP (быстрый отсев):</label>
				<input type="number" id="tcpWorkers">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Параллельные потоки быстрой проверки доступности порта (предварительный отсев мёртвых нод до глубокого чека). Оптимально: 500–1000 — проверка сотен тысяч нод идёт быстро, порт при этом не переполняется (home: 500, mobile: 1000).</div>
			</details>

			<div class="form-row">
				<label>Таймаут TCP (мс):</label>
				<input type="number" id="tcpTimeout">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Сколько ждать установки TCP-соединения в быстром отсеве. Меньше — быстрее отсев, но живые медленные ноды могут быть отброшены. Оптимально: 3000 мс (стандарт в обоих профилях).</div>
			</details>

			<div class="form-row">
				<label>Параллельно проверяемых нод:</label>
				<input type="number" id="deepParallel">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Сколько нод одновременно проходит глубокий чек через sing-box (внутренний лимит — 25 процессов). Каждая нода занимает CPU/RAM. Оптимально: 10–25 (в конфиге home: 30 → 25 с учётом лимита, mobile: 40 → 25).</div>
			</details>

			<div class="form-row">
				<label>Таймаут глубокого чека (сек):</label>
				<input type="number" id="deepTimeout">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Сколько секунд ждать на каждый запрос к сервису через ноду. Меньше — часть медленных, но рабочих нод будет помечена мёртвой. Оптимально: 14–30 с (в конфиге: 14 с — минимальный запас для нескольких запросов).</div>
			</details>

			<div class="form-row">
				<label>Deep: запросов на сервис:</label>
				<input type="number" id="deepRequests">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Сколько запросов к каждому сервису для подтверждения стабильности: нода жива, если прошла не менее 50% запросов. Оптимально: 2–3 (например, 3 запроса — минимум 2 успешных, стандарт в конфиге).</div>
			</details>
		</div>

		<div class="tab-pane" id="tMode">
			<div class="section-label">Сетевой режим</div>
			<div class="radio-group" style="margin-bottom:8px">
				<label class="radio-item">
					<input
						type="radio"
						name="netMode"
						id="modeHome"
						checked
						onchange="onRadioModeChange('home')"
					>
					<span>Домашний (Wi-Fi)</span>
				</label>

				<label class="radio-item">
					<input
						type="radio"
						name="netMode"
						id="modeMobile"
						onchange="onRadioModeChange('mobile')"
					>
					<span>Мобильный (4G/5G)</span>
				</label>
			</div>

			<div class="section-label">Режим проверки</div>
			<div class="radio-group" style="margin-bottom:8px">
				<label class="radio-item">
					<input
						type="radio"
						name="checkMode"
						id="chkModeLight"
						onchange="onCheckModeChange()"
					>
					<span>Лёгкий</span>
				</label>

				<label class="radio-item">
					<input
						type="radio"
						name="checkMode"
						id="chkModeFull"
						checked
						onchange="onCheckModeChange()"
					>
					<span>Полный</span>
				</label>
			</div>

			<div class="form-row" id="lightSourcesRow">
				<label>Лёгкий: источников к проверке:</label>
				<input type="number" id="lightMaxSources">
			</div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Сколько топовых источников (по весам прошлых запусков) проверять в лёгком режиме: только топ-N, а не все. Оптимально: 5–15 — быстрый проход для частых запусков; 0/пусто — без лимита.</div>
			</details>
		</div>

		<div class="tab-pane" id="tServices">
			<div class="section-label">Тестируемые сервисы</div>

			<div class="grid-services" id="servicesGrid"></div>

			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Какие сервисы проверять через ноду (включённые сервисы — обязательный минимум, без него пайплайн не запустится). Чем больше сервисов, тем дольше проверка и тем строже отбор. Оптимально: 1–3 основных.</div>
			</details>
		</div>

		<div class="tab-pane" id="tServer">
			<label class="share-row">
				<input type="checkbox" id="runShareServer">
				<span>Включить локальную раздачу подписок (share_server)</span>
			</label>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Локальный сервер, раздающий сгенерированные подписки вашим устройствам (включается автоматически при генерации). Включайте, если используете результаты на своих ТВ/телефонах.</div>
			</details>

			<label class="share-row">
				<input type="checkbox" id="tvEnabled">
				<span>Генерация TV (только YouTube, домашний режим)</span>
			</label>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Формирует tv.txt — пул нод для ТВ-приложений (только YouTube, домашний режим). Дубликаты с основными файлами подписок не создаются.</div>
			</details>
		</div>

		<div class="tab-pane" id="tAWG">
			<div class="section-label">AmneziaWG / Cloudflare WARP</div>

			<label class="share-row">
				<input type="checkbox" id="awgEnabled" checked>
				<span>Включить WARP-AWG-комбинации в проверку</span>
			</label>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Проверять ноды с оверлеем AmneziaWG / Cloudflare WARP — повышает стабильность, но добавляет время и запросы. Включайте, если нужны AWG-подписки.</div>
			</details>

			<div class="section-label" style="margin-top:12px">
				Записывать AWG-ноды в файлы сервисов:
			</div>

			<div class="grid-services" id="awgServicesGrid"></div>
			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">В какие файлы сервисов писать найденные AWG-ноды (подмножество всех сервисов). Оптимально: в основные используемые сервисы.</div>
			</details>
		</div>

		<div class="tab-pane" id="tUpdate">
			<div class="section-label">Обновление sing-box-lx</div>

			<div class="upd-block">
				<div class="ver-row">
					<label>Текущая версия:</label>
					<span id="currentVersion" class="ver-value">—</span>
				</div>
				<div class="ver-row">
					<label>Доступная версия:</label>
					<span id="newVersion" class="ver-value">—</span>
				</div>
			</div>

			<button
				class="upd-btn"
				id="checkUpdateBtn"
				onclick="checkSingBoxUpdate()"
			>Проверить обновления</button>

			<div id="updateStatus" class="upd-status"></div>

			<details class="hint"><summary>Подробнее</summary>
				<div class="hint-body">Если sing-box.exe отсутствует — он скачивается автоматически при старте программы (последний релиз с GitHub, SHA256-верификация). Кнопка проверяет обновления вручную.</div>
			</details>
		</div>
		</div>
		</div>

	<button
		class="start-btn"
		id="startBtn"
		style="margin-top:18px"
		onclick="goStartPipeline()"
	>
		СТАРТ
	</button>

	<div class="progress-track overall-track">
		<div class="progress-bar" id="overallBar" style="width:0%"></div>
	</div>
	<div class="eta-row">
		<span class="overall-label">ОБЩИЙ ПРОГРЕСС</span>
		<span id="overallText">Ожидание: —</span>
	</div>

	<div class="panel-header" id="progressHeader" onclick="togglePanel('progressHeader','progressBody')">
		<span class="panel-arrow"></span>ДЕТАЛИ ПРОГРЕССА
	</div>
	<div class="panel-body collapsed" id="progressBody">
		<div id="progressContainer"></div>
	</div>

	<button class="start-btn" id="closeBtn" style="display:none;background:#b42323;color:#fff;margin-top:14px" onclick="window.backendClose()">ЗАВЕРШИТЬ И ЗАКРЫТЬ</button>

	<script>
		function setFieldValue(id, value) {
			var element = document.getElementById(id);

			if (element) {
				element.value = value;
			}
		}

		function setCheckboxState(id, checked) {
			var element = document.getElementById(id);

			if (element) {
				element.checked = checked;
			}
		}

		function checkSingBoxUpdate() {
			window.backendCheckUpdate();
		}

		// Сворачиваемая панель: стрелка + скрытие тела
		function togglePanel(headerId, bodyId) {
			var header = document.getElementById(headerId);
			var body = document.getElementById(bodyId);

			if (body.classList.toggle("collapsed")) {
				header.classList.remove("open");
			} else {
				header.classList.add("open");
			}
		}

		// Общий прогрессбар + примерное время ожидания (ETA)
		function updateOverall(percent, eta) {
			var bar = document.getElementById("overallBar");
			var text = document.getElementById("overallText");

			if (percent < 0) {
				bar.classList.add("unknown");
				bar.classList.remove("done");
				bar.style.width = "100%";
			} else {
				bar.classList.remove("unknown");
				var safe = Math.max(0, Math.min(100, Math.round(percent)));
				bar.style.width = safe + "%";

				if (safe >= 100) {
					bar.classList.add("done");
				} else {
					bar.classList.remove("done");
				}
			}

			if (text) {
				text.innerText = "Ожидание: " + (eta || "—");
			}
		}

		// Режим проверки (лёгкий/полный)
		function setCheckMode(mode) {
			document.getElementById("chkModeLight").checked = (mode === "light");
			document.getElementById("chkModeFull").checked = (mode !== "light");
			onCheckModeChange();
		}

		function onCheckModeChange() {
			var isLight = document.getElementById("chkModeLight").checked;
			var row = document.getElementById("lightSourcesRow");

			if (row) {
				row.style.opacity = isLight ? "1" : "0.4";
				row.style.pointerEvents = isLight ? "auto" : "none";
			}
		}

		function setRadioState(mode) {
			document.getElementById("modeMobile").checked = mode === "mobile";
			document.getElementById("modeHome").checked = mode !== "mobile";
			updateTVState();
		}

		function onRadioModeChange(mode) {
			window.backendChangeProfile(mode);
			updateTVState();
		}

		// TV доступен только в домашнем режиме; в мобильном чекбокс заблокирован.
		function updateTVState() {
			var isMobile = document.getElementById("modeMobile").checked;
			document.getElementById("tvEnabled").disabled = isMobile;
		}

		// Вкладки панели настроек
		function switchTab(el) {
			var bar = el.parentElement;
			var body = bar.parentElement;
			bar.querySelectorAll(".tab").forEach(function (t) {
				t.classList.remove("active");
			});
			el.classList.add("active");
			body.querySelectorAll(".tab-pane").forEach(function (p) {
				p.classList.toggle("active", p.id === el.dataset.tab);
			});
		}

		function initServices(allServices, enabledServices) {
			var grid = document.getElementById("servicesGrid");

			grid.innerHTML = "";

			for (var i = 0; i < allServices.length; i++) {
				var service = allServices[i].toLowerCase();
				var checked = enabledServices.includes(service)
					? "checked"
					: "";

				grid.innerHTML +=
					"<label class='checkbox-item'>" +
						"<input type='checkbox' id='chk_" +
						service +
						"' " +
						checked +
						">" +
						"<span>" +
						allServices[i].toUpperCase() +
						"</span>" +
					"</label>";
			}
		}

		// Заполняет сетку AWG (awgServicesGrid) теми же сервисами из конфига.
		// Галочки = в какие файлы сервисов записывать AWG-ноды.
		// Восстанавливает сохранённое состояние чекбоксов.
		function initAWGServices(allServices, awgEnabled, awgServices) {
			var grid = document.getElementById("awgServicesGrid");

			if (!grid) {
				return;
			}

			grid.innerHTML = "";

			// Восстанавливаем состояние главного чекбокса AWG.
			var mainChk = document.getElementById("awgEnabled");

			if (mainChk && awgEnabled !== undefined) {
				mainChk.checked = awgEnabled;
			}

			for (var i = 0; i < allServices.length; i++) {
				var service = allServices[i].toLowerCase();

				// Чекбокс отмечен только если сервис в списке awgServices.
				var checked = (awgServices && awgServices.indexOf(service) >= 0) ? "checked" : "";

				grid.innerHTML +=
					"<label class='checkbox-item'>" +
						"<input type='checkbox' id='awgChk_" +
						service +
						"' " + checked + ">" +
						"<span>" +
						allServices[i].toUpperCase() +
						"</span>" +
					"</label>";
			}
		}

		function updateStage(name, percent, info) {
			var box = document.getElementById("box_" + name);

			if (!box) {
				var container =
					document.getElementById("progressContainer");

				container.innerHTML +=
					"<div class='stage-box' id='box_" + name + "'>" +
						"<div class='stage-label'>" +
							"<span>" +
								name +
							"</span>" +
							"<span class='stage-info' id='text_" + name + "'>" +
								info +
							"</span>" +
						"</div>" +
						"<div class='progress-track'>" +
							"<div " +
								"class='progress-bar' " +
								"id='bar_" + name + "'>" +
							"</div>" +
						"</div>" +
					"</div>";

				box = document.getElementById("box_" + name);
			}

			var text = document.getElementById("text_" + name);
			var bar = document.getElementById("bar_" + name);

			if (text) {
				text.innerText = info;
			}

			if (bar) {
				if (percent < 0) {
					bar.classList.add("unknown");
					bar.classList.remove("done");
					bar.style.width = "100%";
				} else {
					bar.classList.remove("unknown");
					var safePercent =
						Math.max(0, Math.min(100, percent));
					bar.style.width = safePercent + "%";

					if (safePercent >= 100) {
						bar.classList.add("done");
					} else {
						bar.classList.remove("done");
					}
				}
			}
		}

		function setRunState(state) {
			var button = document.getElementById("startBtn");
			var closeBtn = document.getElementById("closeBtn");
			var active = state === "RUNNING" || state === "PAUSING" || state === "RESUMING";
			button.disabled = state === "PAUSING" || state === "RESUMING";
			button.innerText = state === "PAUSED" ? "ПРОДОЛЖИТЬ" : (active ? "ПАУЗА" : "СТАРТ");
			button.style.backgroundColor = state === "COMPLETED" ? "#28a745" : "#60CDFF";
			closeBtn.style.display = state === "COMPLETED" ? "block" : "none";
			setStagePaused(state === "PAUSED" || state === "COMPLETED" || state === "ERROR" || state === "IDLE");
			var disabled = active || state === "PAUSED" || state === "PAUSING" || state === "RESUMING";
			// Все контролы настроек ненажимаемы во время проверки.
			document.querySelectorAll("#settingsBody input").forEach(function(inp) {
				inp.disabled = disabled;
			});
			// tvEnabled дополнительно гаснет в мобильном режиме.
			document.getElementById("tvEnabled").disabled = disabled || document.getElementById("modeMobile").checked;
		}
		function setStagePaused(paused) {
		document.querySelectorAll(".progress-bar.unknown").forEach(function(bar) {
			bar.classList.toggle("paused", paused);
		});
		}

		function goStartPipeline() {
			var state = window.currentRunState || "IDLE";
			if (state === "RUNNING") { window.backendPause(); return; }
			if (state === "PAUSED") { window.backendResume(); return; }
			if (state !== "IDLE" && state !== "COMPLETED" && state !== "ERROR") return;
			setRunState("RUNNING");

			var data = {
				fetcherWorkers:
					parseInt(
						document.getElementById("fetcherWorkers").value
					) || 0,

				tcp:
					parseInt(
						document.getElementById("tcpWorkers").value
					) || 0,

				parallel:
					parseInt(
						document.getElementById("deepParallel").value
					) || 0,

				timeout:
					parseInt(
						document.getElementById("deepTimeout").value
					) || 0,

				tcpTimeout:
					parseInt(
						document.getElementById("tcpTimeout").value
					) || 0,

				checkMode:
					document.getElementById("chkModeLight").checked
						? "light"
						: "full",

				lightMaxSources:
					parseInt(
						document.getElementById("lightMaxSources").value
					) || 0,

				runShareServer:
					document.getElementById("runShareServer").checked,

				tvEnabled:
					document.getElementById("tvEnabled").checked,

				awg: {
					enabled: document.getElementById("awgEnabled").checked,
					services: []
				},

				services: []
			};

			var checkboxes =
				document.querySelectorAll(
					"#servicesGrid input[type=checkbox]"
				);

			checkboxes.forEach(function(chk) {
				if (chk.checked) {
					data.services.push(
						chk.id.replace("chk_", "")
					);
				}
			});

			// AWG-сервисы (галочки из сетки awgServicesGrid)
			var awgCb = document.querySelectorAll("#awgServicesGrid input[id^=awgChk_]");
			awgCb.forEach(function(chk) {
				if (chk.checked) {
					data.awg.services.push(
						chk.id.replace("awgChk_", "")
					);
				}
			});

			window.backendStart(
				JSON.stringify(data)
			);
		}

		// Подстройка высоты окна под контент (ResizeObserver на body).
		var fitPending = false;
		function requestFit() {
			if (fitPending) return;
			fitPending = true;
			requestAnimationFrame(function() {
				fitPending = false;
				if (window.backendFitHeight) {
					window.backendFitHeight(
						document.body.scrollHeight
					);
				}
			});
		}

		if (typeof ResizeObserver !== "undefined") {
			new ResizeObserver(requestFit).observe(
				document.body
			);
		}

		window.addEventListener("load", requestFit);
		requestFit();
	</script>

</body>
</html>
`

type Controller interface {
	Start(context.Context) error
	Stop()
	Pause()
	Resume()
	Status() string
	Progress() *progress.Manager
	Events() *core.Bus
}

type GUI struct {
	cfg          *config.Config
	controller   Controller
	wv           webview.WebView
	mu           sync.Mutex
	isProcessing bool
	updater      *singbox.Updater
	lastEtaPush time.Time
	etaCache     string
	fitHeight    int
}

type PipeData struct {
	FetcherWorkers int      `json:"fetcherWorkers"`
	Tcp            int      `json:"tcp"`
	Parallel       int      `json:"parallel"`
	Timeout        int      `json:"timeout"`
	TcpTimeoutMs   int      `json:"tcpTimeout"`
	CheckMode      string   `json:"checkMode"`
	LightMaxSources int      `json:"lightMaxSources"`
	DeepRequests    int      `json:"deepRequests"`
	RunShareServer  bool     `json:"runShareServer"`
	TVEnabled      bool     `json:"tvEnabled"`
	Services       []string `json:"services"`
	AWG            AWGData  `json:"awg"`
}

// AWGData — AWG/WARP-настройки (универсальные, сервисы для записи нод).
type AWGData struct {
	Enabled  bool     `json:"enabled"`
	Services []string `json:"services"`
}

func New(cfg *config.Config, controller Controller) *GUI {
	updater := singbox.NewUpdater(
		cfg.SingBoxUpdater,
		logger.Log,
		filepath.Join(cfg.Paths.Data, "cache"),
	)
	return &GUI{cfg: cfg, controller: controller, updater: updater}
}

func (g *GUI) ShowAndRun() {
	// При старте: проверяем обновления sing-box-lx, а если sing-box.exe
	// отсутствует — скачиваем последнюю версию (независимо от AutoCheck).
	if g.updater != nil {
		missing := g.updater.ExeMissing()
		if missing || g.cfg.SingBoxUpdater.AutoCheck {
			// 180s — достаточно на скачивание релиза.
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
			report, err := g.updater.CheckIfNeeded(ctx)
			if err != nil {
				logger.Log.Warn("sing-box update check failed", zap.Error(err))
			} else if report.UpdateNeeded {
				logger.Log.Info("downloading sing-box-lx",
					zap.String("version", report.RemoteVersion),
					zap.Bool("exe_missing", missing))
				if _, derr := g.updater.DownloadAndApply(ctx, report); derr != nil {
					logger.Log.Error("sing-box download failed", zap.Error(derr))
				}
			}
			cancel()
		}
	}

	g.wv = webview.New(false)
	defer g.wv.Destroy()

	g.wv.SetTitle("Конвейер VPN: Настройки и Мониторинг")
	g.wv.SetSize(560, 720, webview.HintNone)

	g.wv.Bind("backendStart", func(jsonData string) {
		g.handleBackendStart(jsonData)
	})

	g.wv.Bind("backendPause", func() {
		if g.controller != nil {
			g.controller.Pause()
		}
	})
	g.wv.Bind("backendResume", func() {
		if g.controller != nil {
			g.controller.Resume()
		}
	})
	g.wv.Bind("backendFitHeight", func(height float64) {
		if height < 40 {
			return
		}
		h := int(height) + 6
		g.mu.Lock()
		if h == g.fitHeight {
			g.mu.Unlock()
			return
		}
		g.fitHeight = h
		g.mu.Unlock()
		g.wv.Dispatch(func() {
			g.wv.SetSize(560, h, webview.HintNone)
		})
	})
	g.wv.Bind("backendClose", func() {
		if g.controller != nil {
			g.controller.Stop()
		}
		if g.wv != nil {
			g.wv.Terminate()
		}
	})

	g.wv.Bind("backendCheckUpdate", func() {
		// Запускаем проверку обновления sing-box-lx.
		if g.updater == nil {
			g.wv.Dispatch(func() {
				g.wv.Eval(`document.getElementById('updateStatus').textContent = 'ОБНОВЛЕНИЕ: updater не инициализирован'; document.getElementById('updateStatus').style.color = '#f87171'`)
			})
			return
		}

		g.wv.Dispatch(func() {
			g.wv.Eval(`document.getElementById('updateStatus').textContent = 'ОБНОВЛЕНИЕ: проверяю...'; document.getElementById('updateStatus').style.color = '#94a3b8'`)
		})

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		report, err := g.updater.CheckIfNeeded(ctx)
		if err != nil {
			g.wv.Dispatch(func() {
				g.wv.Eval(fmt.Sprintf("document.getElementById('updateStatus').textContent = 'Ошибка: %s'; document.getElementById('updateStatus').style.color = '#f87171'", err.Error()))
			})
			return
		}

		if report.LocalVersion != "" {
			g.wv.Dispatch(func() {
				g.wv.Eval(fmt.Sprintf("document.getElementById('currentVersion').textContent = '%s'", report.LocalVersion))
			})
		} else {
			g.wv.Dispatch(func() {
				g.wv.Eval("document.getElementById('currentVersion').textContent = 'Не установлен'")
			})
		}

		if report.UpdateNeeded {
			g.wv.Dispatch(func() {
				g.wv.Eval(fmt.Sprintf("document.getElementById('newVersion').textContent = '%s'; document.getElementById('updateStatus').textContent = 'Доступно обновление: %s'; document.getElementById('updateStatus').style.color = '#fbbf24'", report.RemoteVersion, report.RemoteVersion))
			})

			report2, applyErr := g.updater.DownloadAndApply(ctx, report)
			if applyErr != nil {
				g.wv.Dispatch(func() {
					g.wv.Eval(fmt.Sprintf("document.getElementById('updateStatus').textContent = 'Ошибка: %s'; document.getElementById('updateStatus').style.color = '#f87171'", applyErr.Error()))
				})
			} else if report2.Applied {
				g.wv.Dispatch(func() {
					g.wv.Eval(fmt.Sprintf("document.getElementById('updateStatus').textContent = 'Обновлено до %s'; document.getElementById('updateStatus').style.color = '#4ade80'; document.getElementById('currentVersion').textContent = '%s'", report2.RemoteVersion, report2.RemoteVersion))
				})
			}
		} else {
			g.wv.Dispatch(func() {
				g.wv.Eval(fmt.Sprintf("document.getElementById('newVersion').textContent = '%s'; document.getElementById('updateStatus').textContent = 'У вас последняя версия'; document.getElementById('updateStatus').style.color = '#4ade80'", report.RemoteVersion))
			})
		}
	})

	g.wv.Bind("backendChangeProfile", func(mode string) {
		g.mu.Lock()

		if !g.isProcessing {
			if mode == "mobile" {
				g.cfg.NetworkMode = "mobile"
			} else {
				g.cfg.NetworkMode = "home"
			}
			g.mu.Unlock()

			g.wv.Dispatch(func() {
				g.updateUIFields()
			})
			return
		}

		g.mu.Unlock()

		g.wv.Dispatch(func() {
			g.updateUIFields()
		})
	})

	g.wv.SetHtml(indexHTML)
	g.wv.Eval(`window.currentRunState="IDLE";setRunState("IDLE")`)

	go func() {
		time.Sleep(200 * time.Millisecond)

		g.wv.Dispatch(func() {
			g.updateUIFields()
		})
	}()

	g.wv.Run()

	if g.controller != nil {
		g.controller.Stop()
	}
}

func (g *GUI) handleBackendStart(jsonData string) {
	var data PipeData

	if err := json.Unmarshal(
		[]byte(jsonData),
		&data,
	); err != nil {
		return
	}

	g.mu.Lock()

	if g.isProcessing {
		g.mu.Unlock()
		return
	}

	g.isProcessing = true
	g.mu.Unlock()

	if data.FetcherWorkers < 1 {
		data.FetcherWorkers = 1
	}

	if data.Tcp < 1 {
		data.Tcp = 1
	}

	if data.Parallel < 1 {
		data.Parallel = 1
	}

	if data.Timeout < 1 {
		data.Timeout = 1
	}

	g.mu.Lock()

	g.cfg.RunShareServer = data.RunShareServer
	g.cfg.TV.Enabled = data.TVEnabled

	// Режим проверки (лёгкий/полный) и цель лёгкого режима
	if data.CheckMode != "light" {
		data.CheckMode = "full"
	}
	g.cfg.CheckMode = data.CheckMode
	if data.LightMaxSources < 1 {
		data.LightMaxSources = 10
	}
	g.cfg.LightMaxSources = data.LightMaxSources
	if data.DeepRequests < 1 {
		data.DeepRequests = 1
	}
	g.cfg.HomeProfile.DeepRequestsPerService = data.DeepRequests
	g.cfg.MobileProfile.DeepRequestsPerService = data.DeepRequests

	// Общий таймаут TCP-отсева (мс)
	if data.TcpTimeoutMs < 1 {
		data.TcpTimeoutMs = 2500
	}

	services := append(
		[]string(nil),
		data.Services...,
	)

	// AWG-настройки: в какие файлы сервисов записывать AWG-ноды.
	// (Не смешивается с целями проверки EnabledServices.)
	g.cfg.AWG.Enabled = data.AWG.Enabled
	g.cfg.AWG.Services = data.AWG.Services

	if g.cfg.NetworkMode == "mobile" {
		g.cfg.MobileProfile.FetcherWorkers =
			data.FetcherWorkers

		g.cfg.MobileProfile.TCPWorkers =
			data.Tcp

		g.cfg.MobileProfile.DeepNodesParallel =
			data.Parallel

		g.cfg.MobileProfile.DeepTimeoutSec =
			data.Timeout

		g.cfg.MobileProfile.TCPTimeoutMs =
			data.TcpTimeoutMs

		g.cfg.MobileProfile.EnabledServices =
			services
	} else {
		g.cfg.HomeProfile.FetcherWorkers =
			data.FetcherWorkers

		g.cfg.HomeProfile.TCPWorkers =
			data.Tcp

		g.cfg.HomeProfile.DeepNodesParallel =
			data.Parallel

		g.cfg.HomeProfile.DeepTimeoutSec =
			data.Timeout

		g.cfg.HomeProfile.TCPTimeoutMs =
			data.TcpTimeoutMs

		g.cfg.HomeProfile.EnabledServices =
			services
	}

	g.mu.Unlock()

	g.saveConfig()

	if g.controller == nil {
		g.finishRun("ERROR")
		return
	}
	if err := g.controller.Start(context.Background()); err != nil {
		if logger.Log != nil {
			logger.Log.Error("не удалось запустить Engine", zap.Error(err))
		}
		g.finishRun("ERROR")
	} else {
		go g.runPipeline()
	}
}

func (g *GUI) saveConfig() {
	root, err := platform.AppRoot()
	if err != nil {
		return
	}

	path := filepath.Join(
		root,
		"configs",
		"settings.yaml",
	)

	data, err := yaml.Marshal(g.cfg)
	if err != nil {
		return
	}

	_ = os.WriteFile(
		path,
		data,
		0644,
	)
}

func (g *GUI) runPipeline() {
	var ev <-chan core.Event
	var unsubscribe func()
	if g.controller != nil && g.controller.Events() != nil {
		ev, unsubscribe = g.controller.Events().Subscribe(32)
		defer unsubscribe()
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case event, ok := <-ev:
			if ok && (event.Type == core.Complete || event.Type == core.Error) {
				status := g.controller.Status()
				if status == "RUNNING" || status == "PAUSED" {
					status = "COMPLETED"
				}
				g.finishRun(status)
				return
			}
		case <-ticker.C:
			if g.controller == nil {
				return
			}
			status := g.controller.Status()
			g.wv.Dispatch(func() {
				g.wv.Eval(fmt.Sprintf("window.currentRunState=%q;setRunState(%q);setStagePaused(%t)", status, status, status == "PAUSED"))
			})
			if status == "COMPLETED" || status == "ERROR" || status == "IDLE" {
				g.finishRun(status)
				return
			}
			g.updateProgress()
		}
	}
}

func (g *GUI) finishRun(status string) {
	g.mu.Lock()

	if !g.isProcessing {
		g.mu.Unlock()
		return
	}

	g.isProcessing = false

	g.mu.Unlock()

	if g.wv != nil {
		g.wv.Dispatch(func() {
			g.wv.Eval(fmt.Sprintf("window.currentRunState=%q;setRunState(%q);setStagePaused(true)", status, status))
		})
	}

	// Сброс трекера ETA на следующий запуск.
	g.mu.Lock()
	g.lastEtaPush = time.Time{}
	g.etaCache = ""
	g.mu.Unlock()
}

// combineProcessingStages сводит три внутренних потоковых компонента в одну строку GUI.
// В агрегате показываем PARSER counters (число реально обработанных и успешно
// распознанных узлов), а состояние отражает работу всех трёх компонентов.
func combineProcessingStages(snapshot []progress.Stage) []progress.Stage {
	var collector, processorStage, parser progress.Stage
	found, inserted := false, false
	filtered := make([]progress.Stage, 0, len(snapshot)-2)
	for _, st := range snapshot {
		switch st.Name {
		case "COLLECTOR":
			collector = st
			found = true
		case "PROCESSOR":
			processorStage = st
			found = true
		case "PARSER":
			parser = st
			found = true
		}
	}
	if !found {
		return append([]progress.Stage(nil), snapshot...)
	}
	agg := parser
	agg.Name = "PROCESSOR"
	agg.Total = progress.UnknownTotal
	agg.Workers = collector.Workers + processorStage.Workers + parser.Workers
	agg.Active = collector.Active || processorStage.Active || parser.Active
	agg.Done = collector.Done && processorStage.Done && parser.Done
	// Счётчики берем у PARSER: это число обработанных узлов, а не сумма
	// трёх стадий, которая повторно посчитала бы одни и те же узлы.
	agg.Processed, agg.Success, agg.Failed = parser.Processed, parser.Success, parser.Failed
	agg.Produced, agg.Alive = parser.Produced, parser.Alive
	agg.State = progress.Waiting
	for _, st := range []progress.Stage{collector, processorStage, parser} {
		if st.State == progress.Paused {
			agg.State = progress.Paused
			break
		}
		if st.State == progress.FailedState {
			agg.State = progress.FailedState
			continue
		}
		if st.State == progress.Running || st.State == progress.Stalled {
			agg.State = st.State
		}
	}
	if agg.Done {
		agg.State = progress.Completed
	}
	for _, st := range snapshot {
		switch st.Name {
		case "COLLECTOR", "PROCESSOR", "PARSER":
			if !inserted {
				filtered = append(filtered, agg)
				inserted = true
			}
		default:
			filtered = append(filtered, st)
		}
	}
	return filtered
}

func (g *GUI) updateProgress() {
	g.mu.Lock()

	if !g.isProcessing ||
		g.controller == nil ||
		g.wv == nil {
		g.mu.Unlock()
		return
	}

	wv := g.wv
	controller := g.controller

	g.mu.Unlock()

	snapshot := combineProcessingStages(controller.Progress().Snapshot())

	for _, stage := range snapshot {
		switch stage.Name {
		case "FETCHER", "COLLECTOR / PROCESSOR / PARSER", "TCP CHECK", "DEEP CHECK":
		default:
			continue
		}

		percent := 0
		info := "Ожидание..."

		if stage.State == progress.Waiting {
			percent = 0
			info = "Ожидание запуска этапа"
		} else if stage.State == progress.Paused {
			percent = -1
			info = fmt.Sprintf("Пауза · Обработано: %d · Успешно: %d", stage.Processed, stage.Success)
		} else if stage.Total == progress.UnknownTotal {
			percent = -1
			info = fmt.Sprintf("Обработано: %d · Успешно: %d", stage.Processed, stage.Success)
		} else if stage.Total > 0 {
			percent = stage.Processed * 100 / stage.Total
			if percent > 100 {
				percent = 100
			}
			info = fmt.Sprintf("%d%% · Обработано: %d/%d · Успешно: %d", percent, stage.Processed, stage.Total, stage.Success)
		} else if stage.Name == "FETCHER" {
			info = fmt.Sprintf("Источников: %d · Успешно: %d", stage.Processed, stage.Success)
		} else {
			info = fmt.Sprintf("Обработано: %d · Успешно: %d", stage.Processed, stage.Success)
		}
		if stage.Done {
			percent = 100
			info = fmt.Sprintf("Завершено · Обработано: %d · Успешно: %d", stage.Processed, stage.Success)
		}

		// DEEP CHECK: справа от прогрессбара — счётчики по каждому сервису,
		// итог (все) внизу блока.
		if stage.Name == "DEEP CHECK" && stage.State != progress.Waiting {
			counts := g.controller.Progress().ServiceCounts("DEEP CHECK")
			if len(counts) > 0 {
				names := make([]string, 0, len(counts))
				for svc := range counts {
					names = append(names, svc)
				}
				sort.Strings(names)

				var sb strings.Builder
				for _, svc := range names {
					fmt.Fprintf(&sb, "%s: %d\n", svc, counts[svc])
				}
				if stage.Done {
					fmt.Fprintf(&sb, "Всего: %d", stage.Success)
				}
				info = sb.String()
			} else if stage.Success > 0 {
				info = fmt.Sprintf("Успешно: %d", stage.Success)
			}
		}

		stageName := stage.Name
		stagePercent := percent
		stageInfo := info

		wv.Dispatch(func() {
			js := fmt.Sprintf(
				"updateStage(%q, %d, %q)",
				stageName,
				stagePercent,
				stageInfo,
			)

			wv.Eval(js)
		})
	}

	// Общий прогрессбар + примерное время ожидания (ETA по стадии DEEP CHECK)
	{
		known, completed := 0.0, 0.0
		var deepStage progress.Stage

		for _, st := range snapshot {
			if st.Total == progress.UnknownTotal {
				continue
			}
			known++

			switch {
			case st.Done:
				completed += 1
			case st.Total > 0:
				completed += float64(st.Processed) / float64(st.Total)
			}

			if st.Name == "DEEP CHECK" {
				deepStage = st
			}
		}

		// Общий прогресс: суммы по бандам с фиксированными весами

		// Веса нормализованы в 1.0: TCP — не более 20% общего прогресса.
		fetcherBand := 0.1
		procBand := 0.1
		tcpBand := 0.2
		deepBand := 0.6

		var fetcherFrac, procFrac, tcpFrac, deepFrac float64

		for _, st := range snapshot {
			// Определяем фракцию для стадии:
			// - Waiting → 0
			// - Done → 1
			// - Running with известным Total → processed/total (clamp 0..1)
			// - Running с unknown total → 0 (резерв, не прыжок вверх)
			var frac float64
			switch {
			case st.State == progress.Waiting:
				frac = 0
			case st.Done:
				frac = 1
			case st.Total != progress.UnknownTotal && st.Total > 0:
				frac = float64(st.Processed) / float64(st.Total)

				if frac > 1.0 {
					frac = 1.0
				}
			default: // Running && unknown total — резерв, не прыжок вверх
				frac = 0
			}

			switch st.Name {
			case "FETCHER":
				fetcherFrac = frac
			case "PROCESSOR":
				procFrac = frac
			case "TCP CHECK":
				tcpFrac = frac
			case "DEEP CHECK":
				deepFrac = frac
			}
		}

		// Общий прогресс: сумма весов • фракций
		var completedBands = fetcherBand*fetcherFrac + procBand*procFrac + tcpBand*tcpFrac + deepBand*deepFrac
		var overallPercent int
		if completedBands > 0 {
			overallPercent = int(completedBands * 100)
		} else {
			overallPercent = -1
		}

		// ETA: обновляем не чаще 1 секунды.
		var etaText string

		if !deepStage.Done && deepStage.Total > 0 && deepStage.Processed > 0 {
			if time.Since(deepStage.StartedAt).Seconds() > 1 {
				rate := float64(deepStage.Processed) / time.Since(deepStage.StartedAt).Seconds()

				if rate > 0 {
					remain := (float64(deepStage.Total) - float64(deepStage.Processed)) / rate
					newEta := formatEta(remain)

					if newEta != "" && (time.Since(g.lastEtaPush) >= time.Second || g.lastEtaPush.IsZero()) {
						g.lastEtaPush = time.Now()
						g.etaCache = newEta
					}
				}
			}

			etaText = g.etaCache
		} else if deepStage.Done {
			// Deep завершён — сбрасываем кэш, чтобы не показывать устаревшее ETA.
			g.etaCache = ""
		}

		p, e := overallPercent, etaText

		wv.Dispatch(func() {
			wv.Eval(fmt.Sprintf(
				"updateOverall(%d, %q)",
				p,
				e,
			))
		})
	}
}

// formatEta converts remaining seconds to a human-readable ETA string.
func formatEta(seconds float64) string {
	if seconds < 60 {
		return fmt.Sprintf(
			"%ds",
			int(seconds),
		)
	}

	m := int(seconds) / 60
	if m < 60 {
		return fmt.Sprintf(
			"%dm %ds",
			m,
			int(seconds)%60,
		)
	}

	h := m / 60

	return fmt.Sprintf(
		"%dh %dm",
		h,
		m%60,
	)
}

func (g *GUI) updateUIFields() {
	g.mu.Lock()

	if g.wv == nil ||
		g.cfg == nil {
		g.mu.Unlock()
		return
	}

	wv := g.wv
	cfg := g.cfg

	profile := cfg.GetActiveProfile()

	networkMode := cfg.NetworkMode
	runShareServer := cfg.RunShareServer
	tvEnabled := cfg.TV.Enabled

	fetcherWorkers := profile.FetcherWorkers
	tcpWorkers := profile.TCPWorkers
	tcpTimeoutMs := profile.TCPTimeoutMs
	deepParallel := profile.DeepNodesParallel
	deepTimeout := profile.DeepTimeoutSec
	checkMode := cfg.CheckMode
	lightMaxSources := cfg.EffectiveLightMaxSources()
	deepRequests := profile.DeepRequestsPerService
	if deepRequests < 1 {
		deepRequests = 1
	}

	enabledServices := append(
		[]string(nil),
		profile.EnabledServices...,
	)

	allServices := make(
		[]string,
		0,
		len(cfg.AllServices),
	)

	for service := range cfg.AllServices {
		allServices = append(
			allServices,
			service,
		)
	}

	g.mu.Unlock()

	sort.Strings(allServices)

	allServicesJSON, err :=
		json.Marshal(allServices)

	if err != nil {
		return
	}

	enabledServicesJSON, err :=
		json.Marshal(enabledServices)

	if err != nil {
		return
	}

	wv.Eval(fmt.Sprintf(
		"setRadioState(%q)",
		networkMode,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('fetcherWorkers', '%d')",
		fetcherWorkers,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('tcpWorkers', '%d')",
		tcpWorkers,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('deepParallel', '%d')",
		deepParallel,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('deepTimeout', '%d')",
		deepTimeout,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('tcpTimeout', '%d')",
		tcpTimeoutMs,
	))

	wv.Eval(fmt.Sprintf(
		"setCheckMode(%q)",
		checkMode,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('lightMaxSources', '%d')",
		lightMaxSources,
	))

	wv.Eval(fmt.Sprintf(
		"setFieldValue('deepRequests', '%d')",
		deepRequests,
	))

	wv.Eval(fmt.Sprintf(
		"setCheckboxState('runShareServer', %t)",
		runShareServer,
	))

	wv.Eval(fmt.Sprintf(
		"setCheckboxState('tvEnabled', %t)",
		tvEnabled,
	))

	wv.Eval(fmt.Sprintf(
		"initServices(%s, %s)",
		string(allServicesJSON),
		string(enabledServicesJSON),
	))

	// AWG-сервисы: восстанавливаем сохранённое состояние чекбоксов.
	awgEnabled := cfg.AWG.Enabled
	awgServices := cfg.AWG.Services
	if awgServices == nil {
		awgServices = []string{}
	}

	awgEnabledJSON, _ := json.Marshal(awgEnabled)
	awgServicesJSON, _ := json.Marshal(awgServices)

	wv.Eval(fmt.Sprintf(
		"initAWGServices(%s, %s, %s)",
		string(allServicesJSON),
		string(awgEnabledJSON),
		string(awgServicesJSON),
	))

	// Текущая/новая версии sing-box-lx (для вкладки ОБНОВЛЕНИЕ).
	if g.updater != nil {
		localVersion, _, _ := g.updater.GetCurrentVersion()
		if localVersion != "" {
			wv.Eval(fmt.Sprintf("document.getElementById('currentVersion').textContent = '%s'", localVersion))
		}
	}
}
