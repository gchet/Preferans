import { test, expect } from "@playwright/test";
import { spawn, ChildProcess } from "node:child_process";
import { resolve } from "node:path";

let processHandle: ChildProcess;
let url: string;

test.beforeEach(async () => {
  const root = resolve("..");
  processHandle = spawn(
    resolve(root, ".build/preferans-test.exe"),
    ["-headless", "-update-port", "-1", "-data", resolve(root, `.build/discard-size-${Date.now()}`)],
    { cwd: root, windowsHide: true },
  );
  url = await new Promise<string>((done, reject) => {
    processHandle.stdout!.once("data", (b) => done(String(b).trim()));
    processHandle.once("error", reject);
  });
});
test.afterEach(() => { processHandle.kill(); });

// Tablet landscape sizes (and a portrait one): the 12-card hand with the discard
// tray must keep the card size, and the tray must not cover the side seats.
for (const [width, height] of [[1280, 800], [1024, 768], [1440, 900], [800, 1280]]) {
  test(`cards keep their size while discarding ${width}x${height}`, async ({ page }) => {
    const headers = { "X-Preferans-Token": new URL(url).hash.slice(1) };
    await page.request.post(new URL("/api", url).href, { headers, data: { action: "create", players: 4, target: 30, name: "Player", bots: true } });
    let stage = "auction";
    let cards = 10;
    let revision = 5000;
    await page.route("**/api", async (route) => {
      if (route.request().postDataJSON()?.action !== "status") return route.fallback();
      const response = await route.fetch(), body = await response.json();
      body.data.roomMode = false;
      const view = body.data.view;
      if (view) {
        const hand = Array.from({ length: cards }, (_, i) => i);
        Object.assign(view, {
          stage, revision, round: 3, seat: 0, actor: 0, turn: 0, dealer: 3, declarer: 0, aiVoiceBots: true,
          actions: ["declare"], hand, playHand: hand, legal: [], trick: [], trickNo: 0,
          talon: stage === "discard" ? [10, 11] : undefined, talonShown: false, talonThrown: false,
        });
        view.players.forEach((p: any, i: number) => { p.count = i === 0 ? cards : 10; });
      }
      await route.fulfill({ response, json: body });
    });
    await page.setViewportSize({ width, height });
    await page.goto(url);
    const measure = async () => {
      await expect(page.locator(".hand .card")).toHaveCount(cards);
      await page.waitForTimeout(900);
      return page.evaluate(() => {
        const box = (e: Element) => e.getBoundingClientRect();
        const tray = document.querySelector(".discard-tray");
        const seats = [...document.querySelectorAll(".playing-field .player:not(.player-top) .player-cards")].map(box);
        const overlaps = !!tray && seats.some((s) => s.right > box(tray).left && s.left < box(tray).right && s.bottom > box(tray).top);
        return { card: Math.round(box(document.querySelector(".hand .card")!).height), tray: !!tray, overlaps };
      });
    };
    const before = await measure();
    stage = "discard"; cards = 12; revision++;
    const during = await measure();
    expect(during).toEqual({ card: before.card, tray: true, overlaps: false });
  });
}