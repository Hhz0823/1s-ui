'use strict';
'require view';

return view.extend({
	handleSaveApply: null,
	handleSave: null,
	handleReset: null,

	render: function() {
		const refresh = E('button', { 'type': 'button', 'class': 'btn cbi-button' }, _('刷新'));
		const open = E('a', { 'class': 'btn cbi-button cbi-button-action', 'target': '_blank',
			'rel': 'noopener noreferrer', 'referrerpolicy': 'no-referrer' });
		const status = E('p', { 'role': 'status', 'style': 'overflow-wrap:anywhere' });
		const panel = E('div');
		const toolbar = E('div', { 'style': 'display:flex;flex-wrap:wrap;align-items:center;gap:.6em;margin-bottom:1em' },
			[E('strong', { 'style': 'margin-right:auto' }, '1S-UI'), refresh, open]);

		async function load() {
			refresh.disabled = true;
			open.style.display = 'none';
			open.removeAttribute('href');
			panel.textContent = '';
			status.textContent = _('正在检查 1S-UI…');
			const controller = new AbortController();
			const timer = setTimeout(() => controller.abort(), 6000);
			const opts = { cache: 'no-store', credentials: 'omit',
				referrerPolicy: 'no-referrer', signal: controller.signal };
			try {
				const response = await fetch(L.resource('onesui-port.json'), { ...opts, redirect: 'error' });
				const port = (await response.text()).trim();
				if (!response.ok || !/^[1-9][0-9]{0,4}$/.test(port) || Number(port) > 65535)
					throw new Error();
				const secure = location.protocol === 'https:';
				if (Number(port) === Number(location.port || (secure ? 443 : 80)))
					throw new Error();

				const url = 'http://' + location.hostname + ':' + port + '/';
				if (secure) {
					status.textContent = _('LuCI 正在使用 HTTPS，无法内嵌 HTTP 面板。如在可信局域网内，可手动另开面板并独立登录。') + ' ' + url;
					open.textContent = _('另开 HTTP 面板');
				} else {
					// Browsers require the default redirect mode for an opaque no-cors request.
					await fetch(url + '.well-known/1s-ui/config.js', { ...opts, mode: 'no-cors' });
					status.textContent = '';
					open.textContent = _('另开面板');
					panel.appendChild(E('iframe', { 'title': '1S-UI', 'src': url, 'referrerpolicy': 'no-referrer',
						'style': 'display:block;width:100%;border:0;min-height:22rem;height:calc(100vh - 12rem);height:calc(100dvh - 12rem)' }));
				}
				open.href = url;
				open.style.display = '';
			} catch (e) {
				status.textContent = _('无法连接 1S-UI。请检查服务、面板端口和 Web 前端，确认后刷新。');
			} finally {
				clearTimeout(timer);
				refresh.disabled = false;
			}
		}

		refresh.addEventListener('click', load);
		load();
		return E('div', {}, [toolbar, status, panel]);
	}
});
