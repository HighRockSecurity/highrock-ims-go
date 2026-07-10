//
// See the file COPYRIGHT for copyright information.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//

// Tests for bsModal, which wraps a native <dialog> element (replacing Bootstrap's
// Modal during the Tailwind migration).

import { beforeEach, expect, test } from "vitest";
import { bsModal } from "../typescript/ims.ts";

beforeEach((): void => {
    document.body.innerHTML = "";
});

function newModal(): HTMLDialogElement {
    const dialog = document.createElement("dialog");
    dialog.className = "modal";
    document.body.append(dialog);
    return dialog;
}

test("show() opens the dialog as a modal", (): void => {
    const dialog = newModal();

    bsModal(dialog).show();

    expect(dialog.open).toBe(true);
});

test("hide() closes an open dialog", (): void => {
    const dialog = newModal();
    const modal = bsModal(dialog);

    modal.show();
    modal.hide();

    expect(dialog.open).toBe(false);
});

test("toggle() flips the dialog open state", (): void => {
    const dialog = newModal();
    const modal = bsModal(dialog);

    modal.toggle();
    expect(dialog.open).toBe(true);

    modal.toggle();
    expect(dialog.open).toBe(false);
});
