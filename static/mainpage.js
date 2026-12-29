// Copyright (c) 2020 by Juliusz Chroboczek.

// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.  IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

'use strict';

document.getElementById('groupform').onsubmit = async function(e) {
    e.preventDefault();
    clearError();
    let groupinput = document.getElementById('group')
    let button = document.getElementById('submitbutton');

    let group = groupinput.value.trim();
    if(group === '')
        return;
    let url = '/group/' + group + '/';
    let statusUrl = url + '.status.json';

    try {
        groupinput.disabled = true;
        button.disabled = true;
        try {
            let resp = await fetch(statusUrl, {
                method: 'HEAD',
            });
            if(!resp.ok) {
                if(resp.status === 404)
                    displayError('No such group');
                else
                    displayError(`The server said: ${resp.status} ${resp.statusText}`);
                return;
            }
        } catch(e) {
            displayError(`Couldn't connect: ${e.toString()}`);
            return;
        }
    } finally {
        groupinput.disabled = false;
        button.disabled = false;
    }

    location.href = url;
};

var clearErrorTimeout = null;

function displayError(message) {
    clearError();
    let p = document.getElementById('errormessage');
    p.textContent = message;
    clearErrorTimeout = setTimeout(() => {
        let p = document.getElementById('errormessage');
        p.textContent = '';
        clearErrorTimeout = null;
    }, 2500);
}

function clearError() {
    if(clearErrorTimeout != null) {
        clearTimeout(clearErrorTimeout);
        clearErrorTimeout = null;
    }
}

async function listPublicGroups() {
    let section = document.getElementById('public-groups');
    let list = document.getElementById('public-groups-table');

    let l;
    try {
        let r = await fetch('/public-groups.json');
        if(!r.ok)
            throw new Error(`${r.status} ${r.statusText}`);
        l = await r.json();
    } catch(e) {
        list.textContent = `Couldn't fetch groups: ${e}`;
        section.classList.remove('nogroups');
        return;
    }

    if(l.length === 0) {
        section.classList.add('nogroups');
        return;
    }

    section.classList.remove('nogroups');

    for(let i = 0; i < l.length; i++) {
        let group = l[i];
        let card = document.createElement('a');
        card.classList.add('group-card');
        card.href = group.location;

        let name = document.createElement('h3');
        name.classList.add('group-name');
        name.textContent = group.displayName || group.name;
        card.appendChild(name);

        if(group.description) {
            let description = document.createElement('p');
            description.classList.add('group-description');
            description.textContent = group.description;
            card.appendChild(description);
        }

        let meta = document.createElement('p');
        meta.classList.add('group-meta');
        if(group.redirect) {
            meta.textContent = 'Remote group';
        } else {
            let count = group.clientCount;
            let text = count === 1 ? '1 participant' :
                `${count} participants`;
            meta.textContent = group.locked ? `${text} · locked` : text;
        }
        card.appendChild(meta);

        list.appendChild(card);
    }
}


listPublicGroups();
