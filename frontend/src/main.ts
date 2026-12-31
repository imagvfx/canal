'use strict';

import * as App from '../wailsjs/go/main/App.js'

window.onload = async function() {
	// the count follows the list: its items, the hidden ones among them, and the selection.
	let countObserver = new MutationObserver(redrawEntryCount);
	countObserver.observe(querySelector("#entryList"), {childList: true, subtree: true, attributes: true, attributeFilter: ["class"]});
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
	let taskSortDirection = closest(target, "#taskSortDirection");
	if (taskSortDirection) {
		if (!taskSortDirection.classList.contains("disabled")) {
			let taskSort = querySelector("#taskSort") as HTMLSelectElement;
			let flipped = taskSort.dataset.direction == "-" ? "+" : "-";
			setTaskSort(flipped + taskSort.value);
		}
		return;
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
				// double click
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

// toggleMyTasks turns my tasks on or off and shows the list of the new mode.
async function toggleMyTasks(on: boolean) {
	try {
		await App.SetAssignedOnly(on);
	} catch (err) {
		// The option may not be restored when user run the App next time.
		// But not a fatal error. Just log it.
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

// toggleTaskStatusFilter turns the status filter on or off and reloads the tasks.
async function toggleTaskStatusFilter(on: boolean) {
	try {
		await App.SetTaskStatusFilter(on);
	} catch (err) {
		// same as the my tasks option, not a fatal error.
		console.log(err);
	}
	reloadTaskView().catch(logError);
}

// toggleTaskStatus adds the status to the picked ones, or removes it when it is picked.
// The tasks are reloaded only when the filter is on.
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
		// same as the my tasks option, not a fatal error.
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

// setTaskGroupBy changes the level the tasks are grouped by.
// It goes up to the new group level when the current path is below it.
async function setTaskGroupBy(groupBy: string) {
	try {
		await App.SetTaskGroupBy(groupBy);
	} catch (err) {
		// same as the my tasks option, not a fatal error.
		console.log(err);
	}
	try {
		let app = await App.State();
		if (app.AtLeaf) {
			if (app.TaskPaths.includes(app.Path)) {
				// opened from the task list, go up to its new group level.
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

// setTaskSort changes the property the tasks are sorted by.
// They are sorted by path when no property comes with the direction.
async function setTaskSort(prop: string) {
	try {
		rememberSelected();
		await App.SetTaskSort(prop);
		await App.ReloadEntry();
		await redrawAll();
		setSelected(true);
	} catch (err) {
		logError(err);
	}
}

// reloadTaskView refreshes tasks at the current folder, or goes up to the task list from a leaf.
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

// showMyTasks searches tasks again, and shows them at the current path when the task list has it.
// From a leaf or a path below the group level, it goes up to the level that lists it.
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
		let msg = "opening scene file...";
		log(msg);
		await App.OpenScene(app.Path, elem, ver, prog);
		rememberPath(app.Path);
		await App.ReloadUserSetting();
		// redrawAll clears the log, so log after it.
		await redrawAll();
		log(msg);
		// Clear the message after a few seconds, unless another one replaced it.
		let bar = querySelector("#statusBar");
		setTimeout(function() {
			if (bar.innerText == msg) {
				clearLog();
			}
		}, 3000);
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
	let taskSort = closest(target, "#taskSort") as HTMLSelectElement;
	if (taskSort) {
		taskSort.blur();
		// the direction stays as it was.
		setTaskSort((taskSort.dataset.direction || "+") + taskSort.value);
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

	// NOTE: metaKey is used instead of both ctrl or alt on mac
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
			// use the first line, when pasted text is multi-line.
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
			log("creating scene file...");
			App.NewElement(app.Path, name, prog).then(async function() {
				rememberPath(app.Path);
				await App.ReloadUserSetting();
				await App.ReloadEntry();
				// redrawAll clears the log, so log after it.
				await redrawAll();
				log("scene file created");
			}).catch(logError);
		}
		oninput();
		return;
	}

	// keyboard navigation
	if (ev.code == "ArrowUp") {
		let items = document.querySelectorAll(".item:not(.hidden)") as NodeListOf<HTMLElement>;
		if (!items) {
			// there isn't any item.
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
			// there isn't any item.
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
		// there are already hidden scenes, will conflict with search
		if (
			ev.code.startsWith("Key") || ev.code.startsWith("Digit") || ev.code.startsWith("Numpad") ||
			ev.code == "Minus" || ev.code == "Backspace" || ev.code == "Escape"
		) {
			// wierd, but Minus also represent underscore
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
				// need to select a new item
				if (sel) {
					// hidden item shouldn't be selected.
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
	t.style.position = "fixed"; // prevents scrolling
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
		// the address line shows where the selection of the list leads.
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
	let taskSort = querySelector("#taskSort") as HTMLSelectElement;
	let openDirButton = querySelector("#openCurrentDir");
	if (!app.User) {
		myTasksButton.classList.add("disabled");
		myTasksButton.classList.remove("on");
		taskGroupBy.classList.add("disabled");
		taskGroupBy.disabled = true;
		taskSort.classList.add("disabled");
		taskSort.disabled = true;
		querySelector("#taskSortDirection").classList.add("disabled");
		openDirButton.dataset.path = "";
		return;
	}
	myTasksButton.classList.remove("disabled");
	myTasksButton.classList.toggle("on", app.Options.AssignedOnly);
	taskGroupBy.classList.toggle("disabled", !app.Options.AssignedOnly);
	taskGroupBy.disabled = !app.Options.AssignedOnly;
	taskGroupBy.value = app.Options.TaskGroupBy || "";
	await redrawTaskSort(app, taskSort);
	await refreshOpenDirButton(openDirButton, app.Path);
}

// redrawTaskSort fills the sort menu with the properties of a task, and picks the chosen one.
// The direction button works also when no property is chosen, on the order of paths.
async function redrawTaskSort(app: any, taskSort: HTMLSelectElement) {
	// the choice stays shown while my tasks is off, only disabled.
	let disabled = !app.Options.AssignedOnly;
	taskSort.classList.toggle("disabled", disabled);
	taskSort.disabled = disabled;
	let options = [new Option("(sort-by)", "")];
	let props = await App.TaskSortProperties();
	for (let prop of props) {
		options.push(new Option(prop, prop));
	}
	let chosen = app.Options.TaskSort || "";
	let direction = chosen.startsWith("-") ? "-" : "+";
	taskSort.replaceChildren(...options);
	taskSort.value = chosen.slice(1);
	taskSort.dataset.direction = direction;
	let taskSortDirection = querySelector("#taskSortDirection");
	taskSortDirection.classList.toggle("disabled", disabled);
	taskSortDirection.classList.toggle("descending", direction == "-");
}

// redrawTaskStatusMenu draws the filter toggle, the status button, and the statuses in the popup.
async function redrawTaskStatusMenu(app: any) {
	let menu = querySelector("#taskStatusMenu");
	let popup = querySelector("#taskStatusPopup");
	let toggle = querySelector("#taskStatusToggle");
	let button = querySelector("#taskStatusButton");
	// the options stay shown but do not work, when my tasks is off.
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
		if (status) {
			dot.style.backgroundColor = await App.TaskStatusColor(status) || "#dddddd";
		}
		div.append(check, dot, document.createTextNode(status || "(none)"));
		children.push(div);
	}
	if (app != currentApp) {
		// redrawn with a newer state while waiting.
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

// leadPath returns the path the right key would follow from the selection.
// It is the remembered path below the selected item, or below the current path when nothing is selected.
// It is "" when the right key leads nowhere.
function leadPath(app: any): string {
	let entryList = document.querySelector("#entryList") as HTMLElement;
	let sel = entryList.querySelector(".item.selected:not(.hidden)") as HTMLElement;
	if (sel) {
		if (!sel.dataset.path) {
			// a scene.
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

// redrawPathTrail draws the address line again, after the selection changed.
function redrawPathTrail() {
	if (!currentApp) {
		return;
	}
	setCurrentPath(currentApp);
}

// setCurrentPath draws the current path in the address line, as links to each part.
// The path the right key would follow from the selection comes after it in a faint color.
// drawStatusDot colors dot with the status of ent, as forge draws its statusDot.
// With temp, the temp status of ent is drawn over the color.
// The dot is grey when ent has no status.
async function drawStatusDot(dot: HTMLElement, ent: any, temp: boolean) {
	// an entry without any property comes with null.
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
		// forge takes a temp status that is not blank as set.
		dot.classList.add("temp");
		dot.title += " (temp)";
	}
}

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
			// the root already ends with a slash.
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
				// the path comes from memory, the entry might be gone.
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

// taskGroupDepth returns the path depth of the group-by level, 0 when tasks are not grouped.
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

// pathDepth returns the number of names in the path.
function pathDepth(path: string): number {
	return path.split("/").filter(p => p != "").length;
}

// pathPrefix returns the first depth names of the path as a path.
function pathPrefix(path: string, depth: number): string {
	let parts = path.split("/").filter(p => p != "").slice(0, depth);
	return parts.length == 0 ? "/" : "/" + parts.join("/");
}

// taskListParent returns the folder that lists the task of the path under the grouping.
function taskListParent(path: string, groupBy: string): string {
	let depth = Math.min(taskGroupDepth(groupBy), Math.max(0, pathDepth(path) - 1));
	return pathPrefix(path, depth);
}

// workdayLeft returns the number of workdays from start to end, skipping weekends.
// It is negative when end has passed.
// It is the same as workdayLeft of forge, keep them the same.
function workdayLeft(start: Date, end: Date): number {
	let startDay = new Date(start.toDateString());
	let endDay = new Date(end.toDateString());
	let day = 24 * 60 * 60 * 1000;
	let startWeek = startDay.getTime() - (startDay.getDay() * day);
	let endWeek = endDay.getTime() - (endDay.getDay() * day);
	let n = (endWeek - startWeek) / (7 * day) * 5;
	n -= Math.min(startDay.getDay(), 5);
	n += Math.min(endDay.getDay(), 5);
	return n;
}

// ddayForm writes the days left as a d-day, like "D-3", or "D+2" when passed.
// It is the same as ddayForm of forge, keep them the same.
function ddayForm(n: number): string {
	let c = "+";
	if (n >= 0) {
		c = "-";
	}
	return "D" + c + String(Math.abs(n));
}

// redrawEntryCount shows the number of the items shown in the entry list.
// With a selection, the position of the selected item comes before it, like "3/37".
// At a leaf it counts the elements, as their folded versions are hidden items too.
// It shows nothing when nothing is listed.
function redrawEntryCount() {
	let shown = Array.from(querySelectorAll("#entryList .entry.item:not(.hidden), #entryList .scene.latest:not(.hidden)"));
	let count = shown.length > 0 ? String(shown.length) : "";
	let sel = document.querySelector("#entryList .item.selected") as HTMLElement | null;
	if (sel) {
		let elem = sel.closest(".element");
		if (elem) {
			// a version takes the position of its element.
			sel = elem.querySelector(".scene.latest") as HTMLElement;
		}
		let i = shown.indexOf(sel);
		if (i >= 0) {
			count = (i + 1) + "/" + count;
		}
	}
	querySelector("#entryCount").innerText = count;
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
			let due = ent.Property["due"];
			if (due) {
				// the same form as forge: workdays left as a d-day, marked when close or passed.
				let n = workdayLeft(new Date(), new Date(due.Value));
				let dueLabel = document.createElement("div");
				dueLabel.classList.add("dueLabel");
				dueLabel.classList.toggle("coming", n <= 3);
				dueLabel.innerText = ddayForm(n);
				div.append(dueLabel);
			}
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

// showInEntryList scrolls only the entry list to show the item.
// scrollIntoView would also scroll the page, which moves the whole app.
// With "start" the item goes to the top, with "nearest" the list moves the least to show it.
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

// pickedChild keeps the name of the child the user picked last in each folder, while the app runs.
// It is the only memory of the selection: the list, the address line, and the keys all read it.
let pickedChild: {[folder: string]: string} = {};

// rememberPath sets the picked child of every folder on the way to the path.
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

// rememberedPath follows the picked children down from the folder, and returns where they end.
// It is the folder itself when nothing was picked in it.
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

// rememberSelected remembers the selected item, or the current path when no entry is selected.
// It is for before an option draws the list again, as the selected item may be one the user did not pick.
function rememberSelected() {
	let sel = document.querySelector("#entryList .item.selected") as HTMLElement;
	if (sel && sel.dataset.path) {
		rememberPath(sel.dataset.path);
		return;
	}
	let currentEntry = document.querySelector("#currentEntry") as HTMLElement;
	rememberPath(currentEntry.dataset.path as string);
}

// goUp goes up from the path and selects the item it came from.
// It keeps going up while that item is not listed, so the view does not stop with nothing selected.
// The folders it passes are not drawn.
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
			// levels below the group level are not listed, go back to the group level.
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

// siblingPath returns the task next to the current one, or the previous one when dir is -1.
// In my tasks it is the next task that was found.
// Out of my tasks it is not a sibling in the strict sense, but the task of the same name
// below a sibling of its parent, such as from 010/comp to 020/comp.
// The sibling tasks of one parent are of other kinds, so the same task of the next parent is the one beside it.
// It is "" at a folder, or when there is no such task.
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
			// the sibling does not have the task, pass it.
			continue;
		}
		return task;
	}
	return "";
}

// goSibling goes to the task siblingPath gives.
// Nothing moves when there is none.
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

// redrawSiblingButtons dims the buttons that have nowhere to go.
async function redrawSiblingButtons(app: any) {
	let buttons: [string, number][] = [["#prevSiblingButton", -1], ["#nextSiblingButton", 1]];
	for (let [id, dir] of buttons) {
		let target = await siblingPath(app, dir);
		let state = await App.State();
		if (state.Path != app.Path) {
			// the view moved while looking, the buttons are drawn again for the new path.
			return;
		}
		querySelector(id).classList.toggle("disabled", target == "");
	}
}

// goDown goes to the end of the faint path in the address line.
// It is for when the item on the remembered path is not listed, so nothing is selected.
// It does not stop on the way, as the next item might not be listed there either.
async function goDown(app: any) {
	let target = leadPath(app);
	if (target == "") {
		return;
	}
	try {
		await App.GoTo(target);
	} catch (err) {
		// the entry might be gone. keep the remembered path, the down key ends this.
		logError(err);
		return;
	}
	await redrawAll();
	setSelected(true);
}

// selectedAt is the path setSelected ran for last, to know whether the view moved since then.
let selectedAt = "";

// setSelected selects the item on the path remembered for the current folder.
// In my tasks a task is listed by its full path, so the item can be any step of that path.
// When that item is not listed, nothing is selected after the view moved,
// so the right key can still go along the path.
// The first item is selected instead when the same folder was drawn again, or when nothing is remembered.
// Without fallbackSelection the first item is never selected.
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
		// show 1 + 1/2 items above selected item, if possible.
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

// selectElement selects the first scene that belongs to one of the elements.
function selectElement(elems: string[]) {
	let scenes = querySelectorAll("#entryList .scene.latest");
	for (let scene of Array.from(scenes)) {
		// the main element doesn't have a name in scene files.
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

// recentEntries keeps the entries of the recent paths, for their status.
// The state holds the recent paths only as paths.
let recentEntries: {[path: string]: Promise<any>} = {};

// recentEntriesOf is the recent paths recentEntries was read for.
let recentEntriesOf = "";

// recentEntry returns the entry of a recent path.
// It is read from the host once, until the recent paths change.
function recentEntry(app: any, path: string): Promise<any> {
	let paths = app.RecentPaths.join("\n");
	if (paths != recentEntriesOf) {
		// a status may have changed since, read them again.
		recentEntries = {};
		recentEntriesOf = paths;
	}
	if (!recentEntries[path]) {
		recentEntries[path] = App.GetEntry(path);
	}
	return recentEntries[path];
}

function redrawRecentPaths(app: any) {
	let cnt = querySelector("#recentPaths");
	let children = [];
	for (let path of app.RecentPaths) {
		let div = document.createElement("div");
		div.classList.add("recentPath");
		div.classList.add("link");
		div.dataset.path = path;
		let dot = document.createElement("div");
		dot.classList.add("statusDot");
		recentEntry(app, path).then(function(ent) {
			return drawStatusDot(dot, ent, false);
		}).catch(function() {
			// the entry might be gone, the dot stays grey.
		});
		div.append(dot, document.createTextNode(path));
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
		// draw entry info from root to current entry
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
		// when we are in a shot or asset, it will show the parts
		// so we can navigate conviniently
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
	// should unhide the popup to get bounding rect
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
