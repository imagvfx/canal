'use strict';

import * as App from '../wailsjs/go/main/App.js'

window.onload = async function() {
	try {
		await App.Prepare();
		await redrawAll();
	} catch(err) {
		logError(err);
	}
	let currentEntry = document.querySelector("#currentEntry") as HTMLElement;
	rememberPath(currentEntry.dataset.path as string);
}

function closest(from: HTMLElement, query: string): HTMLElement {
	return from.closest(query)!
}

function querySelector(query: string): HTMLElement {
	return document.querySelector(query) as HTMLElement
}

function querySelectorAll(query: string): NodeListOf<HTMLElement> {
	return document.querySelectorAll(query) as NodeListOf<HTMLElement>
}

let lastSceneClick = Date.now();
let HoveringRecentPath: HTMLElement | null = null;

window.onclick = async function(ev) {
	let altLike = ev.altKey || ev.metaKey;
	let target = (<HTMLElement> ev.target);
	let contextMenu = closest(target, "#contextMenu");
	if (!contextMenu) {
		let menu = querySelector("#contextMenu");
		menu.style.display = "none";
	}
	let bookmark = closest(target, ".entryBookmark");
	if (bookmark) {
		try {
			await App.GoTo(bookmark.innerText);
			redrawAll();
		} catch (err: any) {
			logError(err);
		}
	}
	let backButton = closest(target, "#backButton");
	if (backButton) {
		App.GoBack().then(redrawAll).catch(logError);
	}
	let forwardButton = closest(target, "#forwardButton");
	if (forwardButton) {
		App.GoForward().then(redrawAll).catch(logError);
	}
	let reloadButton = closest(target, "#reloadButton");
	if (reloadButton) {
		App.ReloadEntry().then(redrawAll).catch(logError);
	}
	let loginButton = closest(target, "#loginButton");
	if (loginButton) {
		try {
			log("waiting for login...");
			await App.Login();
			await redrawAll();
		} catch (err: any) {
			if (!String(err).includes("context canceled")) {
				logError(err);
			}
		}
	}
	let logoutButton = closest(target, "#logoutButton");
	if (logoutButton) {
		try {
			await App.Logout();
			redrawAll();
		} catch (err: any) {
			logError(err);
		}
	}
	let urlLink = closest(target, "#urlLink");
	if (urlLink) {
		let app = await App.State();
		App.OpenURL(app.Path).catch(logError);
	}
	let myTasksButton = closest(target, "#myTasksButton");
	if (myTasksButton) {
		if (!myTasksButton.classList.contains("disabled")) {
			toggleMyTasks(!myTasksButton.classList.contains("on"));
		}
	}
	let taskStatusToggle = closest(target, "#taskStatusToggle");
	if (taskStatusToggle) {
		if (!taskStatusToggle.classList.contains("disabled")) {
			toggleTaskStatusFilter(!taskStatusToggle.classList.contains("on"));
		}
	}
	let taskStatusButton = closest(target, "#taskStatusButton");
	if (taskStatusButton) {
		if (!taskStatusButton.classList.contains("disabled")) {
			querySelector("#taskStatusPopup").classList.toggle("hidden");
		}
	}
	let taskStatus = closest(target, ".taskStatus");
	if (taskStatus) {
		toggleTaskStatus(taskStatus.dataset.status as string);
	}
	if (!taskStatusButton && !closest(target, "#taskStatusPopup")) {
		querySelector("#taskStatusPopup").classList.add("hidden");
	}
	if (closest(target, "#prevSiblingButton")) {
		goSibling(-1).catch(logError);
		return;
	}
	if (closest(target, "#nextSiblingButton")) {
		goSibling(1).catch(logError);
		return;
	}
	let openDirButton = closest(target, ".openDirButton");
	if (openDirButton) {
		let path = openDirButton.dataset.path as string;
		if (!path) {
			logError(openDirButton.dataset.err);
			return;
		}
		try {
			await App.OpenDir(path);
		} catch (err) {
			logError(err);
		}
	}
	let scene = closest(target, "#entryList .scene");
	if (scene) {
		let expander = closest(target, ".sceneListExpander");
		if (expander) {
			let showing = expander.dataset.showing as string;
			let expand = !showing
			toggleSceneListExpander(expander, expand);
		} else {
			let scenes = querySelectorAll("#entryList .scene");
			scenes.forEach(s => s.classList.remove("selected"));
			scene.classList.add("selected");
			if (ev.detail == 2) {
				// 더블 클릭
				let now = Date.now();
				let ellapsed = now - lastSceneClick;
				if (ellapsed < 300) {
					openScene(scene);
				}
			} else {
				lastSceneClick = Date.now()
			}
		}
	}
	let recentPath = closest(target, ".recentPath");
	if (recentPath) {
		try {
			let path = recentPath.dataset.path as string;
			await App.GoTo(path);
			rememberPath(path);
			redrawAll();
		} catch (err) {
			logError(err);
		}
	}
	let addProgramLink = closest(target, "#addProgramLink");
	if (addProgramLink) {
		toggleAddProgramLinkPopup();
	}
	let addProgramLinkPopup = closest(target, "#addProgramLinkPopup");
	if (addProgramLinkPopup) {
		let item = closest(target, ".addProgramLinkPopupItem");
		if (item) {
			toggleAddProgramLinkPopup();
			let prog = item.dataset.value as string;
			toggleNewElementButton(prog).catch(logError);
		}
	}
	if (!addProgramLink && !addProgramLinkPopup) {
		hideAddProgramLinkPopup();
	}
	let newElementButton = closest(target, ".newElementButton");
	if (newElementButton) {
		if (!newElementButton.classList.contains("invalid")) {
			let prog = newElementButton.dataset.prog as string;
			addNewElementField(prog);
		}
	} else {
		let newElementField = closest(target, ".newElementField");
		if (newElementField == null) {
			removeNewElementField();
		}
	}
	let pathLink = closest(target, ".pathLink");
	if (pathLink) {
		let path = pathLink.dataset.path as string;
		App.GoTo(path).then(redrawAll).catch(logError);
		return;
	}
	let entryLink = closest(target, ".entryLink");
	if (entryLink) {
		let path = entryLink.innerText as string;
		App.GoTo(path).then(redrawAll).catch(logError);
		return;
	}
	let pathText = closest(target, ".pathText");
	if (pathText) {
		let path = pathText.innerText;
		if (altLike) {
			try {
				await App.Open(path)
			} catch (err) {
				log("failed to open: " + path);
			}
		} else {
			copyToClipboard(path);
			log("path copied: " + path);
		}
	}
}

window.onmouseover = async function(ev) {
	let target = (<HTMLElement> ev.target);
	let altLike = ev.altKey || ev.metaKey;
	let recentPath = closest(target, ".recentPath");
	if (recentPath) {
		HoveringRecentPath = recentPath;
		if (altLike) {
			showThumbnailPopup(recentPath);
		}
	} else {
		HoveringRecentPath = null;
		hideThumbnailPopup();
	}
}

// toggleMyTasks는 my tasks를 켜거나 끄고, 새 모드의 목록을 보여준다.
async function toggleMyTasks(on: boolean) {
	try {
		await App.SetAssignedOnly(on);
	} catch (err) {
		// 다음에 앱을 켤 때 옵션이 되살아나지 않을 수 있다.
		// 하지만 치명적인 에러는 아니다. 로그만 남긴다.
		console.log(err);
	}
	try {
		rememberSelected();
		if (on) {
			await showMyTasks();
		} else {
			await App.ReloadEntry();
			await redrawAll();
			setSelected(true);
		}
	} catch (err) {
		logError(err);
	}
}

// toggleTaskStatusFilter는 상태 필터를 켜거나 끄고, 태스크를 다시 불러온다.
async function toggleTaskStatusFilter(on: boolean) {
	try {
		await App.SetTaskStatusFilter(on);
	} catch (err) {
		// my tasks 옵션과 마찬가지로 치명적인 에러가 아니다.
		console.log(err);
	}
	reloadTaskView().catch(logError);
}

// toggleTaskStatus는 상태를 고른 것에 더하거나, 이미 골랐으면 뺀다.
// 필터가 켜져 있을 때만 태스크를 다시 불러온다.
async function toggleTaskStatus(status: string) {
	let app = await App.State();
	let picked = app.Options.TaskStatuses as string[];
	if (picked.includes(status)) {
		picked = picked.filter(s => s != status);
	} else {
		picked = [...picked, status];
	}
	try {
		await App.SetTaskStatuses(picked);
	} catch (err) {
		// my tasks 옵션과 마찬가지로 치명적인 에러가 아니다.
		console.log(err);
	}
	if (app.Options.TaskStatusFilter) {
		reloadTaskView().catch(logError);
	} else {
		let next = await App.State();
		currentApp = next;
		redrawTaskStatusMenu(next).catch(logError);
	}
}

// setTaskGroupBy는 태스크를 묶는 단계를 바꾼다.
// 현재 경로가 새 단계보다 아래면 그 단계까지 올라간다.
async function setTaskGroupBy(groupBy: string) {
	try {
		await App.SetTaskGroupBy(groupBy);
	} catch (err) {
		// my tasks 옵션과 마찬가지로 치명적인 에러가 아니다.
		console.log(err);
	}
	try {
		let app = await App.State();
		if (app.AtLeaf) {
			if (app.TaskPaths.includes(app.Path)) {
				// 태스크 목록에서 열었으니, 새로 묶는 단계까지 올라간다.
				rememberPath(app.Path);
				await App.GoTo(taskListParent(app.Path, groupBy));
				await redrawAll();
				setSelected(true);
				return;
			}
			currentApp = app;
			redrawOptionBar(app).catch(logError);
			return;
		}
		rememberSelected();
		let depth = taskGroupDepth(groupBy);
		if (pathDepth(app.Path) > depth) {
			await App.GoTo(pathPrefix(app.Path, depth));
		} else {
			await App.ReloadEntry();
		}
		await redrawAll();
		setSelected(true);
	} catch (err) {
		logError(err);
	}
}

// reloadTaskView는 현재 폴더의 태스크를 새로 고치거나, 리프에서는 태스크 목록으로 올라간다.
async function reloadTaskView() {
	rememberSelected();
	let app = await App.State();
	if (app.AtLeaf) {
		await showMyTasks();
		return;
	}
	await App.ReloadEntry();
	await redrawAll();
	setSelected(true);
}

// showMyTasks는 태스크를 다시 찾고, 태스크 목록에 현재 경로가 있으면 거기서 보여준다.
// 리프나 묶는 단계보다 아래의 경로에서는, 그것을 나열하는 단계까지 올라간다.
async function showMyTasks() {
	let app = await App.State();
	let groupBy = app.Options.TaskGroupBy;
	let depth = taskGroupDepth(groupBy);
	if (app.AtLeaf) {
		await App.GoTo(taskListParent(app.Path, groupBy));
	} else if (pathDepth(app.Path) > depth) {
		await App.GoTo(pathPrefix(app.Path, depth));
	} else {
		await App.ReloadEntry();
	}
	await redrawAll();
	setSelected(true);
}

async function openScene(scene: HTMLElement) {
	try {
		let app = await App.State();
		let elem = scene.dataset.elem as string;
		let ver = scene.dataset.ver as string;
		let prog = scene.dataset.prog as string;
		await App.OpenScene(app.Path, elem, ver, prog);
		rememberPath(app.Path);
		await App.ReloadUserSetting();
		redrawAll();
	} catch(err) {
		logError(err);
	}
}

function toggleSceneListExpander(expander: HTMLElement, expand: boolean) {
	if (expand) {
		expander.dataset.showing = "1";
	} else {
		expander.dataset.showing = "";
	}
	let elem = expander.closest(".element") as HTMLElement;
	let vers = elem.querySelectorAll(".scene:not(.latest)") as NodeListOf<HTMLElement>;
	for (let v of Array.from(vers)) {
		if (expand) {
			v.classList.remove("hidden");
		} else {
			v.classList.add("hidden");
		}
	}
}

function showThumbnailPopup(recentPath: HTMLElement) {
	let popup = querySelector("#thumbnailPopup");
	popup.classList.remove("on");
	let item = document.createElement("img") as HTMLImageElement;
	item.style.width = "96px";
	item.style.height = "54px";
	let path = recentPath.dataset.path as string;
	App.GetThumbnail(path).then(function(thumb) {
		item.src = thumb;
		popup.classList.add("on");
	}).catch(logError);
	let rect = recentPath.getBoundingClientRect();
	popup.style.top = rect.bottom + 6 + "px";
	popup.style.left = rect.left + "px";
	popup.replaceChildren(item);
}

function hideThumbnailPopup() {
	let popup = querySelector("#thumbnailPopup");
	popup.classList.remove("on");
}

let entryList = querySelector("#entryList");

entryList.oncontextmenu = async function(ev) {
	ev.preventDefault();
	let menu = querySelector("#contextMenu");
	menu.style.left = ev.pageX + "px";
	menu.style.top = ev.pageY + "px";
	let target = ev.target as HTMLElement;
	let entItem = target.closest(".scene.item") as HTMLElement;
	if (!entItem) {
	    menu.style.display = "none";
		return;
	}
	menu.style.display = "flex";
	let app = await App.State();
	let elem = entItem.dataset.elem as string;
	let prog = entItem.dataset.prog as string;
	let ver = entItem.dataset.ver as string;
	if (ver == "") {
		ver = await App.LastVersionOfElement(app.Path, elem, prog)
	}
	let label = document.createElement("div");
	label.classList.add("contextMenuLabel");
	label.innerText = elem + " / " + ver;
	let item = document.createElement("div");
	item.classList.add("contextMenuItem");
	item.innerText = "publish";
	menu.replaceChildren(label, item);
}

let contextMenu = querySelector("#contextMenu");

contextMenu.oncontextmenu = function(ev) {
	ev.preventDefault();
	let menu = querySelector("#contextMenu");
	menu.style.display = "none";
}

window.onchange = async function(ev) {
	let target = (<HTMLElement> ev.target);

	let taskGroupBy = closest(target, "#taskGroupBy") as HTMLSelectElement;
	if (taskGroupBy) {
		taskGroupBy.blur();
		setTaskGroupBy(taskGroupBy.value);
		return;
	}

	let availableProgramSelect = closest(target, "#availableProgramSelect");
	if (availableProgramSelect) {
		let select = availableProgramSelect as HTMLInputElement;
		if (select.value != "") {
			console.log(select.value);
		}
	}
}

let currentApp: any = null;

window.onkeydown = async function(ev) {
	let target = (<HTMLElement> ev.target);
	if (target.tagName == "SELECT") {
		return;
	}
	let newElementFieldInput = closest(target, ".newElementFieldInput");
	if (!newElementFieldInput && (ev.code == "ArrowUp" || ev.code == "ArrowDown" || ev.code == "PageUp" || ev.code == "PageDown")) {
		ev.preventDefault();
	}
	let app = currentApp;
	if (!app) {
		app = await App.State();
		currentApp = app;
	}

	// NOTE: 맥에서는 ctrl과 alt 둘 다 대신 metaKey를 쓴다
	let ctrlLike = ev.ctrlKey || ev.metaKey;
	if (ctrlLike) {
		ev.preventDefault();
		if (ev.code == "KeyQ") {
			App.Quit();
		}
		if (ev.code == "KeyR") {
			App.ReloadEntry().then(redrawAll).catch(logError);
		}
		if (ev.code == "KeyC") {
			let sel = document.querySelector<HTMLElement>(".item.selected");
			if (!sel) {
				return;
			}
			let app = await App.State();
			let elem = sel.dataset.elem as string;
			let ver = sel.dataset.ver as string;
			let prog = sel.dataset.prog as string;
			let scene = await App.SceneFile(app.Path, elem, ver, prog);
			copyToClipboard(scene);
			log("path copied: " + scene);
		}
		if (ev.code == "KeyV") {
			let path = await App.GetClipboardText();
			// 붙여넣은 글이 여러 줄이면 첫 줄을 쓴다.
			path = path.trim();
			path = path.split("\n")[0];
			path = path.trim();
			let app = await App.State();
			let host = "https://" + app.Host
			if (path.startsWith(host)) {
				path = path.slice(host.length);
			}
			if (path.startsWith(app.Host)) {
				path = path.slice(app.Host.length);
			}
			if (!path.startsWith("/")) {
				logError("invalid path: " + path);
				return;
			}
			App.GoTo(path).then(async function() {
				await redrawAll();
				rememberPath(path);
			}).catch(logError);
			return;
		}
		if (ev.code == "PageUp") {
			goSibling(-1).catch(logError);
			return;
		}
		if (ev.code == "PageDown") {
			goSibling(1).catch(logError);
			return;
		}
	}
	let altLike = ev.altKey || ev.metaKey;
	if (altLike) {
		ev.preventDefault();
		if (ev.code == "ArrowLeft") {
			App.GoBack().then(redrawAll).catch(logError);
			return;
		}
		if (ev.code == "ArrowRight") {
			App.GoForward().then(redrawAll).catch(logError);
			return;
		}
		if (HoveringRecentPath) {
			showThumbnailPopup(HoveringRecentPath);
		}
	}
	if (ev.code == "F5") {
		ev.preventDefault();
		App.ReloadEntry().then(redrawAll).catch(logError);
		return;
	}

	if (newElementFieldInput) {
		let input = newElementFieldInput as HTMLInputElement;
		let app = await App.State();
		let oninput = function() {
			if (ev.code != "Enter") {
				return;
			}
			let field = closest(input, ".newElementField");
			let prog = field.dataset.prog as string;
			let name = input.value as string;
			field.classList.add("hidden");
			App.NewElement(app.Path, name, prog).then(async function() {
				rememberPath(app.Path);
				await App.ReloadUserSetting();
				await App.ReloadEntry();
			}).then(redrawAll).catch(logError);
		}
		oninput();
		return;
	}

	// 키보드 이동
	if (ev.code == "ArrowUp") {
		let items = document.querySelectorAll(".item:not(.hidden)") as NodeListOf<HTMLElement>;
		if (!items) {
			// 항목이 하나도 없다.
			return;
		}
		let idx = -1
		for (let i = 0; i < items.length; i++) {
			let it = items[i];
			if (it.classList.contains("selected")) {
				idx = i;
				break;
			}
		}
		if (idx != -1) {
			let sel = items[idx];
			sel.classList.remove("selected");
		}
		if (idx <= 0) {
			idx = items.length;
		}
		idx -= 1;
		let sel = items[idx];
		sel.classList.add("selected");
		showInEntryList(sel, "nearest");
		if (!app.AtLeaf) {
			rememberPath(sel.dataset.path as string);
			redrawPathTrail();
		}
		return;
	} else if (ev.code == "ArrowDown") {
		let items = document.querySelectorAll(".item:not(.hidden)") as NodeListOf<HTMLElement>;
		if (items.length == 0) {
			// 항목이 하나도 없다.
			return;
		}
		let idx = -1
		for (let i = 0; i < items.length; i++) {
			let it = items[i];
			if (it.classList.contains("selected")) {
				idx = i;
				break;
			}
		}
		if (idx != -1) {
			let sel = items[idx];
			sel.classList.remove("selected");
		}
		idx += 1;
		if (idx == items.length) {
			idx = 0;
		}
		let sel = items[idx];
		sel.classList.add("selected");
		showInEntryList(sel, "nearest");
		if (!app.AtLeaf) {
			rememberPath(sel.dataset.path as string);
			redrawPathTrail();
		}
		return;
	} else if (ev.code == "PageUp") {
		moveSelectionByPage(-1, app);
		return;
	} else if (ev.code == "PageDown") {
		moveSelectionByPage(1, app);
		return;
	} else if (ev.code == "ArrowLeft") {
		let entryList = document.querySelector("#entryList") as HTMLElement;
		entryList.dataset.search  = "";
		let sel = document.querySelector(".item:not(.hidden).selected") as HTMLElement;
		if (sel) {
			if (sel.classList.contains("scene")) {
				let ver = sel.dataset.ver as string;
				if (ver == "") {
					let expander = sel.querySelector(".sceneListExpander") as HTMLElement;
					let showing = expander.dataset.showing as string ;
					if (showing != "") {
						toggleSceneListExpander(expander, false);
						return;
					}
				} else {
					sel.classList.remove("selected");
					let elem = sel.dataset.elem as string;
					let prog = sel.dataset.prog as string;
					sel = document.querySelector(`.scene[data-elem='${elem}'][data-prog='${prog}'][data-ver='']`) as HTMLElement;
					let expander = sel.querySelector(".sceneListExpander") as HTMLElement;
					toggleSceneListExpander(expander, false);
					sel.classList.add("selected");
					return;
				}
			}
		}
		let ent = document.querySelector("#currentEntry") as HTMLElement;
		let path = ent.dataset.path as string;
		if (path == "/") {
			return;
		}
		rememberPath(path);
		goUp(path).catch(logError);
		return;
	} else if (ev.code == "ArrowRight") {
		let entryList = document.querySelector("#entryList") as HTMLElement;
		entryList.dataset.search  = "";
		let sel = document.querySelector(".item:not(.hidden).selected") as HTMLElement;
		if (sel) {
			if (sel.classList.contains("scene")) {
				let ver = sel.dataset.ver as string;
				if (ver == "") {
					let expander = sel.querySelector(".sceneListExpander") as HTMLElement;
					let showing = expander.dataset.showing as string;
					if (showing == "") {
						toggleSceneListExpander(expander, true);
						return;
					}
				}
				return;
			}
			await onclickElement(sel, true);
			return;
		}
		await goDown(app);
		return;
	} else if (ev.code == "Enter" || ev.code == "NumpadEnter") {
		let entryList = document.querySelector("#entryList") as HTMLElement;
		entryList.dataset.search  = "";
		let sel = document.querySelector(".item:not(.hidden).selected") as HTMLElement;
		if (sel) {
			if (sel.classList.contains("scene")) {
				openScene(sel);
				return;
			}
			await onclickElement(sel, true);
			return;
		}
		await goDown(app);
		return;
	}

	if (!app.AtLeaf) {
		// 이미 숨겨진 씬이 있어서 검색과 충돌한다
		if (
			ev.code.startsWith("Key") || ev.code.startsWith("Digit") || ev.code.startsWith("Numpad") ||
			ev.code == "Minus" || ev.code == "Backspace" || ev.code == "Escape"
		) {
			// 이상하지만 Minus가 밑줄도 나타낸다
			let entryList = document.querySelector("#entryList") as HTMLElement;
			let search = entryList.dataset.search as string;
			if (!search) {
				search = "";
			}
			if (ev.code == "Escape") {
				search = "";
			} else if (ev.code == "Backspace") {
				if (search != "") {
					search = search.slice(0, search.length-1);
				}
			} else {
				search += ev.key;
			}
			entryList.dataset.search = search;
			let items = entryList.querySelectorAll(".item") as NodeListOf<HTMLElement>;
			for (let it of Array.from(items)) {
				if (!it.innerText.toLowerCase().includes(search.toLowerCase())) {
					it.classList.add("hidden");
				} else {
					it.classList.remove("hidden");
				}
			}
			let sel = document.querySelector(".item.selected") as HTMLElement;
			if (!sel || (sel && sel.classList.contains("hidden"))) {
				// 새 항목을 선택해야 한다
				if (sel) {
					// 숨겨진 항목은 선택하면 안 된다.
					sel.classList.remove("selected");
				}
				let firstItem = document.querySelector(".item:not(.hidden)") as HTMLElement;
				if (firstItem) {
					firstItem.classList.add("selected");
				}
			}
			sel = document.querySelector(".item.selected") as HTMLElement;
			if (sel) {
				showInEntryList(sel, "start");
			}
			redrawPathTrail();
			if (search != "") {
				log("searching: " + search);
			} else {
				log("clear search");
			}
		}
	}
}

function moveSelectionByPage(dir: 1 | -1, app: any) {
	let entryList = document.querySelector("#entryList") as HTMLElement;
	let items = entryList.querySelectorAll(".item:not(.hidden)") as NodeListOf<HTMLElement>;
	if (items.length == 0) {
		return;
	}
	let idx = -1;
	for (let i = 0; i < items.length; i++) {
		if (items[i].classList.contains("selected")) {
			idx = i;
			break;
		}
	}
	let listRect = entryList.getBoundingClientRect();
	let findFirstVisible = function(): number {
		for (let i = 0; i < items.length; i++) {
			let r = items[i].getBoundingClientRect();
			if (r.top >= listRect.top - 1 && r.bottom <= listRect.bottom + 1) {
				return i;
			}
		}
		return -1;
	};
	let findLastVisible = function(): number {
		for (let i = items.length - 1; i >= 0; i--) {
			let r = items[i].getBoundingClientRect();
			if (r.top >= listRect.top - 1 && r.bottom <= listRect.bottom + 1) {
				return i;
			}
		}
		return -1;
	};
	let nextIdx = 0;
	if (dir > 0) {
		let lastVisible = findLastVisible();
		if (idx == -1) {
			nextIdx = lastVisible != -1 ? lastVisible : 0;
		} else if (lastVisible > idx) {
			nextIdx = lastVisible;
		} else if (idx < items.length - 1) {
			let nextTop = items[idx + 1].getBoundingClientRect().top;
			entryList.scrollTop += nextTop - listRect.top;
			lastVisible = findLastVisible();
			nextIdx = Math.max(idx + 1, lastVisible);
		} else {
			nextIdx = items.length - 1;
		}
	} else {
		let firstVisible = findFirstVisible();
		if (idx == -1) {
			nextIdx = firstVisible != -1 ? firstVisible : items.length - 1;
		} else if (firstVisible != -1 && firstVisible < idx) {
			nextIdx = firstVisible;
		} else if (idx > 0) {
			let prevBottom = items[idx - 1].getBoundingClientRect().bottom;
			entryList.scrollTop -= listRect.bottom - prevBottom;
			firstVisible = findFirstVisible();
			nextIdx = firstVisible != -1 ? Math.min(idx - 1, firstVisible) : idx - 1;
		} else {
			nextIdx = 0;
		}
	}
	if (idx != -1) {
		items[idx].classList.remove("selected");
	}
	let nextSel = items[nextIdx];
	nextSel.classList.add("selected");
	showInEntryList(nextSel, "nearest");
	if (!app.AtLeaf) {
		rememberPath(nextSel.dataset.path as string);
		redrawPathTrail();
	}
}

window.onkeyup = async function(ev) {
	let altLike = ev.altKey || ev.metaKey;
	if (!altLike) {
		hideThumbnailPopup();
	}
}

function copyToClipboard(msg: string) {
	let t = document.createElement("textarea");
	t.value = msg;
	t.style.position = "fixed"; // 스크롤을 막는다
	document.body.appendChild(t);
	t.focus();
	t.select();
	try {
		document.execCommand("copy");
	} catch (err) {
		logError(err);
		return;
	}
	document.body.removeChild(t);
}

function clearLog() {
	let bar = querySelector("#statusBar");
	bar.classList.remove("error");
	bar.innerText = "";
}

function log(msg: string) {
	let m = msg.split("\n")[0];
	let bar = querySelector("#statusBar");
	bar.classList.remove("error");
	bar.innerText = m;
}

function logError(err: any) {
	console.log(err);
	let e = err.toString().split("\n")[0];
	let bar = querySelector("#statusBar");
	bar.classList.add("error");
	bar.innerText = e;
}

async function redrawAll(): Promise<void> {
	let app = await App.State();
	currentApp = app;
	console.log(app);
	try {
		clearLog();
		redrawLoginArea(app);
		redrawOptionBar(app);
		redrawTaskStatusMenu(app).catch(logError);
		redrawCurrentEntry(app);
		redrawSiblingButtons(app).catch(logError);
		redrawEntryList(app);
		// 주소줄은 목록의 선택이 어디로 이어지는지 보여준다.
		setCurrentPath(app);
		redrawInfoArea(app).catch(logError);
		redrawProgramsBar(app);
		redrawRecentPaths(app);
	} catch (err) {
		logError(err);
	}
}

function redrawProgramsBar(app: any) {
	fillAddProgramLinkPopup(app);
	redrawNewElementButtons(app);
}

function redrawLoginArea(app: any) {
	let loginButton = querySelector("#loginButton");
	let logoutButton = querySelector("#logoutButton");
	let currentUser = querySelector("#currentUser");
	if (!app.User) {
		currentUser.classList.add("hidden");
		logoutButton.classList.add("hidden");
		loginButton.classList.remove("hidden");
	} else {
		loginButton.classList.add("hidden");
		currentUser.classList.remove("hidden");
		logoutButton.classList.remove("hidden");
		if (app.User.Called) {
			currentUser.innerText = app.User.Called;
		} else {
			currentUser.innerText = app.User.Name;
		}
	}
}

async function redrawOptionBar(app: any) {
	let myTasksButton = querySelector("#myTasksButton");
	let taskGroupBy = querySelector("#taskGroupBy") as HTMLSelectElement;
	let openDirButton = querySelector("#openCurrentDir");
	if (!app.User) {
		myTasksButton.classList.add("disabled");
		myTasksButton.classList.remove("on");
		taskGroupBy.classList.add("disabled");
		taskGroupBy.disabled = true;
		openDirButton.dataset.path = "";
		return;
	}
	myTasksButton.classList.remove("disabled");
	myTasksButton.classList.toggle("on", app.Options.AssignedOnly);
	taskGroupBy.classList.toggle("disabled", !app.Options.AssignedOnly);
	taskGroupBy.disabled = !app.Options.AssignedOnly;
	taskGroupBy.value = app.Options.TaskGroupBy || "";
	await refreshOpenDirButton(openDirButton, app.Path);
}

// redrawTaskStatusMenu는 필터 토글, 상태 버튼, 팝업 안의 상태들을 그린다.
async function redrawTaskStatusMenu(app: any) {
	let menu = querySelector("#taskStatusMenu");
	let popup = querySelector("#taskStatusPopup");
	let toggle = querySelector("#taskStatusToggle");
	let button = querySelector("#taskStatusButton");
	// my tasks가 꺼져 있으면 옵션들은 보이지만 동작하지 않는다.
	let disabled = !app.User || !app.Options.AssignedOnly;
	toggle.classList.toggle("disabled", disabled);
	button.classList.toggle("disabled", disabled);
	if (disabled) {
		popup.classList.add("hidden");
	}
	if (!app.User) {
		toggle.classList.remove("on");
		return;
	}
	let children = [];
	for (let status of await App.PossibleTaskStatuses()) {
		let picked = app.Options.TaskStatuses.includes(status);
		let div = document.createElement("div");
		div.classList.add("taskStatus");
		div.classList.toggle("on", picked);
		div.dataset.status = status;
		let check = document.createElement("span");
		check.classList.add("taskStatusCheck");
		check.innerText = "✓";
		let dot = document.createElement("div");
		dot.classList.add("statusDot");
		dot.style.backgroundColor = await App.TaskStatusColor(status) || "#dddddd";
		div.append(check, dot, document.createTextNode(status));
		children.push(div);
	}
	if (app != currentApp) {
		// 기다리는 동안 더 새로운 상태로 다시 그려졌다.
		return;
	}
	toggle.classList.toggle("on", app.Options.TaskStatusFilter);
	button.classList.toggle("muted", !app.Options.TaskStatusFilter);
	let label = querySelector("#taskStatusLabel");
	let count = app.Options.TaskStatuses.length;
	label.innerText = count > 0 ? "status (" + count + ")" : "status";
	popup.replaceChildren(...children);
	let empty = children.length == 0;
	menu.classList.toggle("hidden", empty);
	if (empty) {
		popup.classList.add("hidden");
	}
}

// leadPath는 선택에서 오른쪽 키가 따라갈 경로를 반환한다.
// 선택한 항목 아래의 기억된 경로이고, 선택이 없으면 현재 경로 아래의 기억된 경로다.
// 오른쪽 키로 갈 곳이 없으면 ""다.
function leadPath(app: any): string {
	let entryList = document.querySelector("#entryList") as HTMLElement;
	let sel = entryList.querySelector(".item.selected:not(.hidden)") as HTMLElement;
	if (sel) {
		if (!sel.dataset.path) {
			// 씬이다.
			return "";
		}
		return rememberedPath(sel.dataset.path);
	}
	let lead = rememberedPath(app.Path);
	if (lead == app.Path) {
		return "";
	}
	return lead;
}

// redrawPathTrail은 선택이 바뀐 뒤 주소줄을 다시 그린다.
function redrawPathTrail() {
	if (!currentApp) {
		return;
	}
	setCurrentPath(currentApp);
}

// drawStatusDot은 forge가 statusDot을 그리듯이, ent의 상태로 dot을 칠한다.
// temp를 주면 ent의 임시 상태를 색 위에 그린다.
// ent에 상태가 없으면 점은 회색이다.
async function drawStatusDot(dot: HTMLElement, ent: any, temp: boolean) {
	// 속성이 하나도 없는 항목은 null로 온다.
	let props = ent.Property || {};
	let status = "";
	if (props["status"]) {
		status = props["status"].Eval;
	}
	let color = await App.StatusColor(ent.Type, status);
	if (color) {
		dot.style.backgroundColor = color + "cc";
		dot.style.borderColor = color;
	}
	dot.title = status;
	if (!status) {
		dot.title = "(none)";
	}
	let tempProp = props["temp_status"];
	if (temp && tempProp && tempProp.Value.trim() != "") {
		// forge는 공백이 아닌 임시 상태를 설정된 것으로 본다.
		dot.classList.add("temp");
		dot.title += " (temp)";
	}
}

// setCurrentPath는 현재 경로를 각 부분으로 가는 링크로 주소줄에 그린다.
// 선택에서 오른쪽 키가 따라갈 경로가 그 뒤에 옅은 색으로 온다.
function setCurrentPath(app: any) {
	let currentPath = querySelector("#currentPath");
	let children = [];
	if (app.Entry) {
		let dot = document.createElement("div");
		dot.classList.add("statusDot");
		drawStatusDot(dot, app.Entry, true).catch(logError);
		children.push(dot);
	}
	let under = app.Path + "/";
	if (app.Path == "/") {
		under = "/";
	}
	let goto = ""
	let toks = app.Path.split("/").slice(1);
	let root = document.createElement("span");
	root.id = "forgeRoot";
	root.innerText = app.Host;
	root.classList.add("link");
	root.onclick = async function() {
		rememberPath(app.Path);
		await App.GoTo("/");
		try {
			await redrawAll();
		} catch (err: any) {
			logError(err);
		}
		setSelected(false);
	}
	children.push(root);
	for (let t of toks) {
		let gotoPath = goto + "/" + t;
		goto = gotoPath;
		let span = document.createElement("span");
		span.innerText = "/"
		span.classList.add("link");
		children.push(span)
		span = document.createElement("span");
		span.classList.add("link");
		span.innerText = t
		span.onclick = async function() {
			rememberPath(app.Path);
			await App.GoTo(gotoPath);
			try {
				await redrawAll();
			} catch (err: any) {
				logError(err);
			}
			setSelected(false);
		}
		children.push(span)
	}
	let trailToks: string[] = [];
	let lead = leadPath(app);
	if (lead.startsWith(under)) {
		trailToks = lead.slice(under.length).split("/");
	}
	let trailGoto = under.slice(0, -1);
	for (let i = 0; i < trailToks.length; i++) {
		let t = trailToks[i];
		let gotoPath = trailGoto + "/" + t;
		trailGoto = gotoPath;
		if (app.Path != "/" || i != 0) {
			// 루트는 이미 슬래시로 끝난다.
			let slash = document.createElement("span");
			slash.innerText = "/"
			slash.classList.add("link", "trail");
			children.push(slash)
		}
		let span = document.createElement("span");
		span.classList.add("link", "trail");
		span.innerText = t
		span.onclick = async function() {
			try {
				await App.GoTo(gotoPath);
				await redrawAll();
			} catch (err: any) {
				// 기억에서 온 경로라서 항목이 사라졌을 수 있다.
				logError(err);
				return;
			}
			setSelected(false);
		}
		children.push(span)
	}
	let divider = document.createElement("div");
	divider.classList.add("divider");
	children.push(divider);
	let link = document.createElement("div");
	link.id = "urlLink";
	children.push(link)
	currentPath.replaceChildren(...children);
}

function redrawCurrentEntry(app: any) {
	let ent = querySelector("#currentEntry") as HTMLElement;
	ent.dataset.path = app.Path;
	let entryThumbnail = querySelector("#currentEntryThumbnail") as HTMLImageElement;
	App.GetThumbnail(app.Path).then(function(thumb) {
		entryThumbnail.src = thumb;
	}).catch(logError);
}

let thumbnailObserver: IntersectionObserver | null = null;

// taskGroupDepth는 묶는 단계의 경로 깊이를 반환한다. 태스크를 묶지 않으면 0이다.
function taskGroupDepth(groupBy: string): number {
	switch (groupBy) {
	case "show":
		return 1;
	case "category":
		return 2;
	case "group":
		return 3;
	default:
		return 0;
	}
}

// pathDepth는 경로에 들어 있는 이름의 개수를 반환한다.
function pathDepth(path: string): number {
	return path.split("/").filter(p => p != "").length;
}

// pathPrefix는 경로의 앞 depth개 이름을 경로로 반환한다.
function pathPrefix(path: string, depth: number): string {
	let parts = path.split("/").filter(p => p != "").slice(0, depth);
	return parts.length == 0 ? "/" : "/" + parts.join("/");
}

// taskListParent는 묶는 방식에 따라 경로의 태스크를 나열하는 폴더를 반환한다.
function taskListParent(path: string, groupBy: string): string {
	let depth = Math.min(taskGroupDepth(groupBy), Math.max(0, pathDepth(path) - 1));
	return pathPrefix(path, depth);
}

function redrawEntryList(app: any) {
	let entryList = querySelector("#entryList");
	entryList.dataset.search = "";
	if (thumbnailObserver) {
		thumbnailObserver.disconnect();
		thumbnailObserver = null;
	}
	let children = [];
	if (app.User == "") {
		entryList.replaceChildren();
		return;
	}
	if (app.AtLeaf) {
		for (let e of app.Elements) {
			let elem = document.createElement("div");
			elem.classList.add("element");
			let scene = document.createElement("div");
			scene.classList.add("scene");
			scene.classList.add("item");
			scene.classList.add("latest");
			scene.dataset.elem = e.Name;
			scene.dataset.prog = e.Program;
			scene.dataset.ver = "";
			scene.dataset.thumbPath = app.Path;
			elem.append(scene);
			let thumbEl = document.createElement("img") as HTMLImageElement;
			thumbEl.classList.add("thumbnail");
			scene.append(thumbEl);
			let expander = document.createElement("div");
			expander.classList.add("sceneListExpander");
			expander.dataset.showing = "";
			scene.append(expander);
			if (e.Name == "") {
				scene.append(document.createTextNode("[main] (" + e.Program + ")"));
			} else {
				scene.append(document.createTextNode(e.Name + " (" + e.Program + ")"));
			}
			for (let v of e.Versions) {
				let scene = document.createElement("div");
				scene.classList.add("scene");
				scene.classList.add("item");
				scene.classList.add("hidden");
				scene.dataset.elem = e.Name;
				scene.dataset.prog = e.Program;
				scene.dataset.ver = v.Name;
				scene.innerText = v.Name;
				elem.append(scene);
			}
			children.push(elem);
		}
	} else {
		let prefix = app.Path == "/" ? "/" : app.Path + "/";
		for (let ent of app.Entries) {
			let div = document.createElement("div") as HTMLElement;
			div.classList.add("entry");
			div.classList.add("item");
			let thumbEl = document.createElement("img") as HTMLImageElement;
			thumbEl.classList.add("thumbnail");
			div.append(thumbEl);
			let dot = document.createElement("div");
			dot.classList.add("statusDot");
			drawStatusDot(dot, ent, true).catch(logError);
			div.append(dot);
			let label = ent.Name;
			if (app.Options.AssignedOnly) {
				if (ent.Path.startsWith(prefix)) {
					label = ent.Path.slice(prefix.length);
				} else {
					label = ent.Path.slice(1);
				}
				let elems = app.TaskElements[ent.Path];
				if (elems) {
					label += "/" + elems.join(",");
					div.dataset.taskElems = elems.join(" ");
				}
			}
			div.append(document.createTextNode(label));
			div.dataset.path = ent.Path;
			div.dataset.thumbPath = ent.Path;
			div.onclick = async function() {
				await onclickElement(div, false);
			}
			children.push(div);
		}
	}
	entryList.replaceChildren(...children);
	thumbnailObserver = new IntersectionObserver(function(entries, observer) {
		for (let entry of entries) {
			if (!entry.isIntersecting) {
				continue;
			}
			let el = entry.target as HTMLElement;
			observer.unobserve(el);
			let path = el.dataset.thumbPath;
			if (!path) {
				continue;
			}
			App.GetThumbnail(path).then(function(thumb) {
				if (!el.isConnected) {
					return;
				}
				let thumbEl = el.querySelector(".thumbnail") as HTMLImageElement;
				if (thumbEl) {
					thumbEl.src = thumb;
				}
			}).catch(logError);
		}
	}, {
		root: entryList,
		rootMargin: "200px 0px",
	});
	let thumbItems = entryList.querySelectorAll(".item[data-thumb-path]");
	for (let it of Array.from(thumbItems)) {
		thumbnailObserver.observe(it);
	}
}

// showInEntryList는 항목이 보이도록 항목 목록만 스크롤한다.
// scrollIntoView는 페이지까지 스크롤해서 앱 전체를 움직인다.
// "start"면 항목이 맨 위로 가고, "nearest"면 항목이 보일 만큼만 목록이 움직인다.
function showInEntryList(item: Element, block: "start" | "nearest") {
	let list = document.querySelector("#entryList") as HTMLElement;
	let listTop = list.getBoundingClientRect().top + list.clientTop;
	let rect = item.getBoundingClientRect();
	let above = rect.top - listTop;
	let below = rect.bottom - (listTop + list.clientHeight);
	if (block == "start" || above < 0) {
		list.scrollTop += above;
		return;
	}
	if (below > 0) {
		list.scrollTop += below;
	}
}

// pickedChild는 앱이 켜져 있는 동안, 폴더마다 사용자가 마지막으로 고른 자식의 이름을 담는다.
// 선택에 대한 유일한 기억이다: 목록, 주소줄, 키가 모두 이것을 읽는다.
let pickedChild: {[folder: string]: string} = {};

// rememberPath는 경로까지 가는 길의 모든 폴더에 고른 자식을 정한다.
function rememberPath(path: string) {
	let toks = path.split("/");
	for (let i = 1; i < toks.length; i++) {
		let folder = toks.slice(0, i).join("/");
		if (folder == "") {
			folder = "/";
		}
		pickedChild[folder] = toks[i];
	}
}

// rememberedPath는 폴더에서 고른 자식들을 따라 내려가, 끝나는 곳을 반환한다.
// 그 폴더에서 고른 것이 없으면 폴더 자신이다.
function rememberedPath(folder: string): string {
	let p = folder;
	while (true) {
		let child = pickedChild[p];
		if (!child) {
			break;
		}
		if (p == "/") {
			p = "";
		}
		p = p + "/" + child;
	}
	return p;
}

// rememberSelected는 선택한 항목을, 선택한 항목이 없으면 현재 경로를 기억한다.
// 옵션이 목록을 다시 그리기 전에 쓴다. 선택한 항목이 사용자가 고르지 않은 것일 수 있어서다.
function rememberSelected() {
	let sel = document.querySelector("#entryList .item.selected") as HTMLElement;
	if (sel && sel.dataset.path) {
		rememberPath(sel.dataset.path);
		return;
	}
	let currentEntry = document.querySelector("#currentEntry") as HTMLElement;
	rememberPath(currentEntry.dataset.path as string);
}

// goUp은 경로에서 위로 올라가, 떠나온 항목을 선택한다.
// 그 항목이 나열되지 않는 동안은 계속 올라가서, 아무것도 선택되지 않은 채 멈추지 않는다.
// 지나가는 폴더들은 그리지 않는다.
async function goUp(path: string) {
	let app = await App.State();
	let at = path;
	while (at != "/") {
		let toks = at.split("/");
		toks.pop();
		let parent = toks.join("/");
		if (parent == "") {
			parent = "/";
		}
		if (app.Options.AssignedOnly) {
			// 묶는 단계보다 아래의 단계는 나열되지 않으니, 묶는 단계로 돌아간다.
			parent = taskListParent(at, app.Options.TaskGroupBy);
		}
		await App.GoTo(parent);
		at = parent;
		let under = at == "/" ? "/" : at + "/";
		let step = under + path.slice(under.length).split("/")[0];
		let state = await App.State();
		let listed = false;
		for (let ent of state.Entries) {
			if (ent.Path == step || ent.Path == path) {
				listed = true;
				break;
			}
		}
		if (listed) {
			break;
		}
	}
	await redrawAll();
	setSelected(true);
}

// siblingPath는 현재 태스크의 다음 태스크를, dir이 -1이면 이전 태스크를 반환한다.
// my tasks에서는 찾은 태스크 중 다음 것이다.
// my tasks가 아니면 엄밀한 뜻의 형제가 아니라, 부모의 형제 아래에 있는
// 같은 이름의 태스크다. 010/comp에서 020/comp로 가는 식이다.
// 한 부모의 형제 태스크들은 서로 다른 종류라서, 다음 부모의 같은 태스크가 바로 옆의 것이다.
// 폴더에서나, 그런 태스크가 없으면 ""다.
async function siblingPath(app: any, dir: number): Promise<string> {
	let path = app.Path;
	if (!app.AtLeaf) {
		return "";
	}
	if (app.Options.AssignedOnly) {
		let entries = await App.EntriesAt(taskListParent(path, app.Options.TaskGroupBy));
		let i = entries.findIndex((ent) => ent.Path == path);
		if (i < 0 || i + dir < 0 || i + dir >= entries.length) {
			return "";
		}
		return entries[i + dir].Path;
	}
	let toks = path.split("/");
	let name = toks.pop();
	let parent = toks.join("/");
	toks.pop();
	let grand = toks.join("/");
	if (grand == "") {
		grand = "/";
	}
	let siblings = await App.ListAllEntries(grand);
	let i = siblings.findIndex((ent) => ent.Path == parent);
	if (i < 0) {
		return "";
	}
	for (i += dir; i >= 0 && i < siblings.length; i += dir) {
		let task = siblings[i].Path + "/" + name;
		try {
			await App.GetEntry(task);
		} catch (err) {
			// 이 형제에는 그 태스크가 없으니 지나간다.
			continue;
		}
		return task;
	}
	return "";
}

// goSibling은 siblingPath가 주는 태스크로 간다.
// 없으면 아무것도 움직이지 않는다.
async function goSibling(dir: number) {
	let app = await App.State();
	let target = await siblingPath(app, dir);
	if (target == "") {
		return;
	}
	let elems = null;
	if (app.Options.AssignedOnly && app.TaskElements) {
		elems = app.TaskElements[target];
	}
	rememberPath(target);
	try {
		await App.GoTo(target);
	} catch (err) {
		logError(err);
		return;
	}
	await redrawAll();
	setSelected(true);
	if (elems) {
		selectElement(elems);
	}
}

// redrawSiblingButtons는 갈 곳이 없는 버튼을 흐리게 한다.
async function redrawSiblingButtons(app: any) {
	let buttons: [string, number][] = [["#prevSiblingButton", -1], ["#nextSiblingButton", 1]];
	for (let [id, dir] of buttons) {
		let target = await siblingPath(app, dir);
		let state = await App.State();
		if (state.Path != app.Path) {
			// 찾는 동안 화면이 옮겨졌다. 버튼은 새 경로에서 다시 그려진다.
			return;
		}
		querySelector(id).classList.toggle("disabled", target == "");
	}
}

// goDown은 주소줄의 옅은 경로 끝으로 간다.
// 기억된 경로의 항목이 나열되지 않아 아무것도 선택되지 않았을 때 쓴다.
// 다음 항목도 거기에 나열되지 않을 수 있어서 도중에 멈추지 않는다.
async function goDown(app: any) {
	let target = leadPath(app);
	if (target == "") {
		return;
	}
	try {
		await App.GoTo(target);
	} catch (err) {
		// 항목이 사라졌을 수 있다. 기억된 경로는 그대로 둔다. 아래 키를 누르면 끝난다.
		logError(err);
		return;
	}
	await redrawAll();
	setSelected(true);
}

// selectedAt은 setSelected가 마지막으로 실행된 경로다. 그 뒤로 화면이 옮겨졌는지 알기 위해 둔다.
let selectedAt = "";

// setSelected는 현재 폴더에 기억된 경로 위의 항목을 선택한다.
// my tasks에서는 태스크가 전체 경로로 나열되므로, 그 경로의 어느 단계든 항목일 수 있다.
// 그 항목이 나열되지 않으면, 화면이 옮겨진 뒤에는 아무것도 선택하지 않는다.
// 그래야 오른쪽 키로 그 경로를 계속 따라갈 수 있다.
// 같은 폴더를 다시 그렸거나 기억된 것이 없으면 대신 첫 항목을 선택한다.
// fallbackSelection이 없으면 첫 항목을 선택하는 일은 없다.
function setSelected(fallbackSelection: boolean) {
	let entryList = document.querySelector("#entryList") as HTMLElement;
	let currentEntry = document.querySelector("#currentEntry") as HTMLElement;
	let path = currentEntry.dataset.path as string;
	let moved = path != selectedAt;
	selectedAt = path;
	let sel = null;
	let remembered = rememberedPath(path);
	let p = remembered;
	while (p.length > path.length) {
		sel = entryList.querySelector(".item[data-path='" + p + "']");
		if (sel) {
			break;
		}
		p = p.slice(0, p.lastIndexOf("/"));
	}
	if (!sel && fallbackSelection) {
		if (remembered == path || !moved) {
			sel = entryList.querySelector(".item:not(.hidden)");
		}
	}
	if (sel) {
		sel.classList.add("selected");
		showInEntryList(sel, "start");
		// 가능하면 선택한 항목 위로 항목 1개 반을 보여준다.
		entryList.scrollTop -= 70;
		showInEntryList(sel, "nearest");
	}
	redrawPathTrail();
}

async function onclickElement(div: HTMLElement, fallbackSelection: boolean) {
	rememberPath(div.dataset.path as string);
	try {
		await App.GoTo(div.dataset.path as string);
	} catch (err) {
		logError(err);
		return;
	}
	try {
		await redrawAll();
	} catch (err) {
		logError(err);
	}
	setSelected(fallbackSelection);
	let taskElems = div.dataset.taskElems;
	if (taskElems) {
		selectElement(taskElems.split(" "));
	}
}

// selectElement는 요소들 중 하나에 속한 첫 씬을 선택한다.
function selectElement(elems: string[]) {
	let scenes = querySelectorAll("#entryList .scene.latest");
	for (let scene of Array.from(scenes)) {
		// 메인 요소는 씬 파일에 이름이 없다.
		let elem = scene.dataset.elem || "main";
		if (!elems.includes(elem)) {
			continue;
		}
		let sel = document.querySelector("#entryList .item.selected");
		if (sel) {
			sel.classList.remove("selected");
		}
		scene.classList.add("selected");
		showInEntryList(scene, "nearest");
		return;
	}
}

async function redrawNewElementButtons(app: any) {
	let elemBtns = querySelector("#newElementButtons");
	let children = [];
	for (let prog of app.ProgramsInUse) {
		let btn = document.createElement("div");
		btn.classList.add("newElementButton");
		btn.classList.add("button");
		let p = await App.Program(prog);
		btn.dataset.prog = prog;
		btn.innerText = "+" + prog;
		if (!p) {
			btn.classList.add("invalid");
		}
		if (!app.AtLeaf) {
			btn.classList.add("invalid");
		}
		children.push(btn);
	}
	elemBtns.replaceChildren(...children);
}

function redrawRecentPaths(app: any) {
	let cnt = querySelector("#recentPaths");
	let children = [];
	for (let path of app.RecentPaths) {
		let div = document.createElement("div");
		div.classList.add("recentPath");
		div.classList.add("link");
		div.dataset.path = path;
		div.innerText = path;
		children.push(div);
	}
	cnt.replaceChildren(...children);
}

function isRecent(then: any) {
	let now = Date.now();
	let delta = now - then;
	let day = 24 * 60 * 60 * 1000;
	return delta < day;
}

function addEntryInfoDiv(ent: any) {
	let div = document.createElement("div");
	div.classList.add("entryInfo");
	div.dataset.path = ent.Path;
	div.dataset.type = ent.Type;
	let title = document.createElement("div");
	title.classList.add("title");
	let dot = document.createElement("div");
	dot.classList.add("statusDot");
	title.append(dot);
	let name = document.createElement("div");
	name.classList.add("titleName");
	name.innerText = ent.Name;
	let updated = new Date(ent.UpdatedAt);
	if (isRecent(updated)) {
		let dot = document.createElement("div");
		dot.classList.add("recentlyUpdatedDot");
		dot.classList.add("big");
		name.append(dot);
	}
	title.append(name);
	let divider = document.createElement("div");
	divider.classList.add("divider");
	title.append(divider);
	let info = document.createElement("div");
	info.classList.add("titleInfo");
	title.append(info);
	div.append(title)
	return div
}

async function redrawInfoArea(app: any) {
	let area = querySelector("#infoArea");
	if (!app.User) {
		area.replaceChildren();
		return;
	}
	let ents = [...app.ParentEntries];
	ents.push(app.Entry)

	let children = [];
	for (let ent of ents) {
		// 루트부터 현재 항목까지 항목 정보를 그린다
		if (ent.Path == "/") {
			continue;
		}
		let entProps = [] as any[];
		for (let prop in ent.Property) {
			if (!prop.startsWith(".")) {
				entProps.push(prop);
			}
		}
		if (entProps.length == 0) {
			continue;
		}
		entProps = await App.SortEntryProperties(entProps, ent.Type);
		let entDiv = addEntryInfoDiv(ent);
		let titleDiv = entDiv.querySelector(".title") as HTMLElement;
		let titleNameDiv = entDiv.querySelector(".titleName") as HTMLElement;
		let plistTglDiv = document.createElement("div");
		plistTglDiv.classList.add("propertyListToggle");
		let imageDiv = document.createElement("div");
		imageDiv.classList.add("image");
		plistTglDiv.append(imageDiv);
		titleNameDiv.onclick = function() {
			let on = plistTglDiv.classList.contains("on");
			on = !on;
			let propsDiv = entDiv.querySelector(".entryProperties") as HTMLElement;
			if (on) {
				plistTglDiv.classList.add("on");
				propsDiv.classList.remove("hidden");
			} else {
				plistTglDiv.classList.remove("on");
				propsDiv.classList.add("hidden");
			}
		}
		let openDirButton = document.createElement("div");
		openDirButton.classList.add("openDirButton")
		refreshOpenDirButton(openDirButton, ent.Path)
		titleNameDiv.append(plistTglDiv);
		titleDiv.append(openDirButton);

		await drawStatusDot(entDiv.querySelector(".statusDot") as HTMLElement, ent, false);
		let propsDiv = document.createElement("div");
		propsDiv.classList.add("entryProperties");
		propsDiv.classList.add("hidden");
		entDiv.append(propsDiv);
		let exposedDiv = document.createElement("div");
		exposedDiv.classList.add("exposedProperties");
		entDiv.append(exposedDiv);
		let redrawExposedProperties = async function(ent: any) {
			let app = await App.State();
			let exposedProps = app.ExposedProperties[ent.Type];
			let exposed = new Set(exposedProps);
			let tglDivs = entDiv.querySelectorAll(".propertyToggle");
			for (let tglDiv of Array.from(tglDivs)) {
				tglDiv.classList.remove("on");
			}
			for (let prop of exposed.keys()) {
				let tglDiv = entDiv.querySelector(`.propertyToggle[data-entpath="${ent.Path}"][data-name="${prop}"]`);
				if (!tglDiv) {
					continue;
				}
				tglDiv.classList.add("on");
			}
			let children = [];
			for (let prop of entProps) {
				if (!exposed.has(prop)) {
					continue
				}
				let p = ent.Property[prop];
				let propDiv = document.createElement("div");
				propDiv.classList.add("property");
				let nameDiv = document.createElement("div");
				nameDiv.classList.add("propertyName");
				nameDiv.innerText = p.Name;
				let updated = new Date(p.UpdatedAt);
				if (isRecent(updated)) {
					let dot = document.createElement("div");
					dot.classList.add("recentlyUpdatedDot");
					nameDiv.append(dot);
				}
				let valueDiv = document.createElement("div");
				valueDiv.classList.add("propertyValue");
				let lines = p.Eval.split(/\r?\n/);
				for (let l of lines) {
					if (l.trim() == "") {
						let br = document.createElement("br");
						valueDiv.append(br);
						continue;
					}
					let d = document.createElement("div");
					d.innerText = l;
					if (p.Type == "entry_link") {
						d.classList.add("entryLink");
					} else {
						if (l.startsWith("/")) {
							d.classList.add("pathText");
						}
					}
					valueDiv.append(d);
				}
				propDiv.append(nameDiv, valueDiv);
				children.push(propDiv);
			}
			exposedDiv.replaceChildren(...children);
		}
		for (let prop of entProps) {
			let p = ent.Property[prop];
			let cellDiv = document.createElement("div");
			cellDiv.classList.add("propertyToggleCell");
			let tglDiv = document.createElement("div");
			tglDiv.classList.add("propertyToggle");
			tglDiv.dataset.entpath = ent.Path;
			tglDiv.dataset.name = p.Name;
			tglDiv.innerText = p.Name;
			let updated = new Date(p.UpdatedAt);
			if (isRecent(updated)) {
				let dot = document.createElement("div");
				dot.classList.add("recentlyUpdatedDot");
				tglDiv.append(dot);
			}
			tglDiv.onclick = function() {
				App.ToggleExposeProperty(ent.Type, p.Name).then(function() {
					redrawExposedProperties(ent);
				}).catch(logError);
			}
			cellDiv.append(tglDiv);
			propsDiv.append(cellDiv);
		}
		await redrawExposedProperties(ent);
		children.push(entDiv);
	}
	for (let ent of ents) {
		// 샷이나 에셋 안에 있으면 파트들을 보여줘서
		// 편하게 옮겨 다닐 수 있게 한다
		if (!(ent.Type == "shot" || ent.Type == "asset")) {
			continue
		}
		let parts = [];
		try {
			parts = await App.ListAllEntries(ent.Path);
		} catch(err) {
			logError(err);
			return;
		}
		for (let ent of parts) {
			let entDiv = addEntryInfoDiv(ent);
			entDiv.classList.add("sub");
			let titleDiv = entDiv.querySelector(".title") as HTMLElement;
			titleDiv.classList.add("pathLink", "link");
			titleDiv.dataset.path = ent.Path;
			await drawStatusDot(entDiv.querySelector(".statusDot") as HTMLElement, ent, false);
			let info = entDiv.querySelector(".titleInfo") as HTMLElement;
			info.innerText = ent.Property["assignee"].Eval;
			children.push(entDiv);
		}
	}
	area.replaceChildren(...children);
}

async function refreshOpenDirButton(btn: any, ent: any) {
	let path = "";
	try {
		path = await App.Dir(ent);
	} catch (err: any) {
		btn.dataset.path = "";
		btn.dataset.err = err;
		return;
	}
	btn.dataset.path = path;
	if (path == "") {
		return;
	}
	btn.innerHTML = "";
	try {
		let exists = await App.DirExists(path);
		if (!exists) {
			let newDir = document.createElement("div");
			newDir.classList.add("newDir")
			newDir.innerText = "+"
			btn.append(newDir)
		}
	} catch (err: any) {
		btn.dataset.path = "";
		btn.dataset.err = err;
	}
}

function toggleAddProgramLinkPopup() {
	let popup = querySelector("#addProgramLinkPopup");
	let hidden = popup.classList.contains("hidden");
	// bounding rect를 얻으려면 팝업을 숨김에서 풀어야 한다
	popup.classList.remove("hidden");
	let rect = popup.getBoundingClientRect();
	if (hidden) {
		popup.style.top = String(-rect.height-4) + "px";
		popup.classList.remove("hidden");
	} else {
		popup.classList.add("hidden");
	}
}

function hideAddProgramLinkPopup() {
	let popup = querySelector("#addProgramLinkPopup");
	popup.classList.add("hidden");
}

async function fillAddProgramLinkPopup(app: any) {
	let popup = querySelector("#addProgramLinkPopup");
	let children = [];
	let progs = app.Programs.concat(app.LegacyPrograms)
	for (let prog of progs) {
		let div = document.createElement("div");
		div.classList.add("addProgramLinkPopupItem");
		div.classList.add("button");
		let p = await App.Program(prog);
		if (!p) {
			div.classList.add("legacy");
		}
		div.dataset.value = prog;
		div.innerText = prog;
		children.push(div);
	}
	popup.replaceChildren(...children);
}

async function toggleNewElementButton(prog: string) {
	let app = await App.State();
	try {
		let found = false;
		for (let p of app.ProgramsInUse) {
			if (p == prog) {
				found = true;
				break;
			}
		}
		if (found) {
			await App.RemoveProgramInUse(prog);
		} else {
			await App.AddProgramInUse(prog, app.ProgramsInUse.length);
		}
		app = await App.State();
		await redrawNewElementButtons(app);
	} catch (err) {
		logError(err);
	}
}

function addNewElementField(prog: string) {
	removeNewElementField();
	let field = document.createElement("div");
	field.classList.add("newElementField");
	field.dataset.prog = prog;
	let list = querySelector("#entryList");
	list.append(field);
	let input = document.createElement("input");
	input.classList.add("newElementFieldInput");
	field.append(input);
	let span = document.createElement("span");
	span.innerText = " (" + prog + ")";
	field.append(span);
	input.focus();
}

function removeNewElementField() {
	let field = querySelector(".newElementField");
	if (field) {
		field.remove();
	}
}
