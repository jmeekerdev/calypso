// Reports the titles of tabs through a program outside of the browser, like quickAdapt's extension.
"use strict";

const port = browser.runtime.connectNative("reporter");
port.onDisconnect.addListener((p) => console.error("the host is gone", p.error));

const report = (tab) => port.postMessage({ title: tab.title });
browser.tabs.onUpdated.addListener((id, change, tab) => report(tab), { properties: ["title"] });
browser.tabs.query({}).then((tabs) => tabs.forEach(report));
