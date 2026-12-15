from pathlib import Path
from datetime import datetime
import shutil
import sys

p = Path("web/index.html")

if not p.exists():
    sys.exit("ОШИБКА: web/index.html не найден")

html = p.read_text(encoding="utf-8")

if 'data-tab="wallet"' in html or 'id="wallet"' in html:
    sys.exit("Вкладка Wallet уже присутствует. Повторное добавление отменено.")

nav_anchor = '<button data-tab="network"><span class="ico">⌘</span>Сеть / BFT</button>'
section_anchor = '<section id="network" class="section">'
listener_anchor = "$('token').addEventListener('keydown',e=>{if(e.key==='Enter')$('connect').click()});"

for name, anchor in [
    ("кнопка навигации", nav_anchor),
    ("секция Network", section_anchor),
    ("JS-обработчик в конце скрипта", listener_anchor),
]:
    if anchor not in html:
        sys.exit(f"ОШИБКА: не найден якорь: {name}. Файл не изменён.")

backup = p.with_name(
    "index.html.backup-" + datetime.now().strftime("%Y%m%d-%H%M%S")
)
shutil.copy2(p, backup)

nav = nav_anchor + '\n<button data-tab="wallet"><span class="ico">◈</span>Wallet</button>'

section = r'''
<section id="wallet" class="section">
  <div class="panel">
    <h2>◈ PQC Wallet</h2>
    <p class="muted">Постквантовый кошелёк ML-DSA-65</p>
    <div id="walletStatus" class="notice">Проверка состояния кошелька...</div>
    <button id="walletRefresh" type="button">Обновить статус</button>
  </div>

  <div class="panel">
    <h3>Создать кошелёк</h3>
    <label for="walletCreatePassword">Пароль (не менее 12 символов)</label>
    <input id="walletCreatePassword" type="password" minlength="12" autocomplete="new-password">
    <label for="walletCreateConfirm">Повторите пароль</label>
    <input id="walletCreateConfirm" type="password" minlength="12" autocomplete="new-password">
    <button id="walletCreate" type="button">Создать кошелёк</button>
  </div>

  <div class="panel">
    <h3>Разблокировать / адрес</h3>
    <label for="walletPassword">Пароль кошелька</label>
    <input id="walletPassword" type="password" autocomplete="off">
    <button id="walletAddress" type="button">Получить адрес</button>
    <div id="walletAddressResult" class="mono"></div>
  </div>

  <div class="panel">
    <h3>Подписать транзакцию</h3>
    <label for="walletTo">Адрес получателя (64 hex-символа)</label>
    <input id="walletTo" type="text" maxlength="64" spellcheck="false">
    <label for="walletAmount">Сумма</label>
    <input id="walletAmount" type="number" min="1" step="1">
    <label for="walletNonce">Nonce</label>
    <input id="walletNonce" type="number" min="0" step="1" value="1">
    <button id="walletSign" type="button">Подписать</button>
    <textarea id="walletTransaction" rows="8" readonly placeholder="Подписанная транзакция появится здесь"></textarea>
  </div>

  <div class="panel">
    <h3>Проверить транзакцию</h3>
    <textarea id="walletVerifyInput" rows="8" placeholder="Вставьте JSON транзакции"></textarea>
    <button id="walletVerify" type="button">Проверить подпись</button>
    <div id="walletVerifyResult"></div>
  </div>

  <div class="panel">
    <h3>Результат операции</h3>
    <pre id="walletOutput">Ожидание операции...</pre>
  </div>

  <p class="muted">
    Важно: подписание формирует транзакцию, но не отправляет её в сеть
    и не включает в блокчейн. Баланс и история пока не подключены к консенсусу.
  </p>
</section>
'''

js = r'''
// PQC Wallet UI
const walletOutput = $('walletOutput');

function walletShow(value) {
  walletOutput.textContent = typeof value === 'string'
    ? value : JSON.stringify(value, null, 2);
}

async function loadWallet() {
  const status = $('walletStatus');
  status.textContent = 'Загрузка...';
  try {
    const data = await api('/api/wallet/status');
    status.textContent = data.exists
      ? 'Кошелёк создан. Алгоритм: ' + (data.algorithm || 'не указан')
      : 'Кошелёк ещё не создан.';
  } catch (e) {
    status.textContent = 'Не удалось получить статус: ' + e.message;
  }
}

$('walletRefresh').addEventListener('click', loadWallet);

$('walletCreate').addEventListener('click', async () => {
  const password = $('walletCreatePassword').value;
  const confirm = $('walletCreateConfirm').value;

  if (password.length < 12) return walletShow('Пароль должен содержать не менее 12 символов.');
  if (password !== confirm) return walletShow('Пароли не совпадают.');

  try {
    const data = await api('/api/wallet/create', {
      method: 'POST',
      body: JSON.stringify({password})
    });
    $('walletCreatePassword').value = '';
    $('walletCreateConfirm').value = '';
    walletShow(data);
    await loadWallet();
  } catch (e) {
    walletShow('Ошибка создания: ' + e.message);
  }
});

$('walletAddress').addEventListener('click', async () => {
  const password = $('walletPassword').value;
  if (!password) return walletShow('Введите пароль.');

  try {
    const data = await api('/api/wallet/address', {
      method: 'POST',
      body: JSON.stringify({password})
    });
    $('walletAddressResult').textContent = data.address || '';
    walletShow(data);
    $('walletPassword').value = '';
  } catch (e) {
    walletShow('Ошибка разблокировки: ' + e.message);
  }
});

$('walletSign').addEventListener('click', async () => {
  const password = $('walletPassword').value;
  const to = $('walletTo').value.trim();
  const amountText = $('walletAmount').value.trim();
  const nonceText = $('walletNonce').value.trim();

  if (!password) return walletShow('Введите пароль кошелька.');
  if (!/^[0-9a-fA-F]{64}$/.test(to)) return walletShow('Адрес должен содержать 64 hex-символа.');
  if (!/^[1-9][0-9]*$/.test(amountText)) return walletShow('Введите положительную целую сумму.');
  if (!/^(0|[1-9][0-9]*)$/.test(nonceText)) return walletShow('Некорректный nonce.');

  try {
    const data = await api('/api/wallet/sign', {
      method: 'POST',
      body: JSON.stringify({
        password,
        to,
        amount: amountText,
        nonce: nonceText
      })
    });
    $('walletPassword').value = '';
    $('walletTransaction').value = JSON.stringify(data.transaction, null, 2);
    walletShow(data);
  } catch (e) {
    walletShow('Ошибка подписи: ' + e.message);
  }
});

$('walletVerify').addEventListener('click', async () => {
  let transaction;
  try {
    transaction = JSON.parse($('walletVerifyInput').value);
  } catch (_) {
    return walletShow('Некорректный JSON транзакции.');
  }

  try {
    const data = await api('/api/wallet/verify', {
      method: 'POST',
      body: JSON.stringify({transaction})
    });
    $('walletVerifyResult').textContent = data.valid
      ? 'Подпись действительна'
      : 'Подпись недействительна';
    walletShow(data);
  } catch (e) {
    walletShow('Ошибка проверки: ' + e.message);
  }
});

// Подключаем загрузку при выборе вкладки.
document.querySelector('[data-tab="wallet"]').addEventListener('click', loadWallet);
'''

html = html.replace(nav_anchor, nav, 1)
html = html.replace(section_anchor, section + "\n" + section_anchor, 1)
html = html.replace(listener_anchor, js + "\n" + listener_anchor, 1)

# На мобильном экране уменьшаем количество колонок навигации.
html = html.replace(
    'grid-template-columns:repeat(6,minmax(0,1fr))',
    'grid-template-columns:repeat(4,minmax(0,1fr))'
)

p.write_text(html, encoding="utf-8")
print("Вкладка Wallet добавлена.")
print("Резервная копия:", backup)
print("Изменён файл:", p)
