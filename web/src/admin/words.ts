import type { IconName } from '../shell/icons';
import type { Lang } from '../lib/i18n';

/** Said is a text in both languages. */
type Said = Record<Lang, string>;
const say = (mn: string, en: string): Said => ({ mn, en });

/**
 * What the administration calls each setting and key: a name and one line a
 * person who does not know the code understands. The server's own name and its
 * full description stay on the card, under «Дэлгэрэнгүй». One that is not
 * here (a platform's own) is shown by the server's.
 */
export type GroupId = 'look' | 'signin' | 'security' | 'assistant' | 'running' | 'watching' | 'other';

export const groups: { id: GroupId; icon: IconName; title: Said; text: Said }[] = [
  {
    id: 'look',
    icon: 'image',
    title: say('Нэр ба загвар', 'Name and design'),
    text: say('Платформын нэр, өнгө төрх', 'What the platform is called and looks like'),
  },
  { id: 'signin', icon: 'key', title: say('Нэвтрэлт', 'Signing in'), text: say('Хэн, ямар аргаар нэвтрэх', 'Who signs in, and how') },
  {
    id: 'security',
    icon: 'shield',
    title: say('Хамгаалалт', 'Security'),
    text: say('Нэвтрэлтийн хугацаа, хязгаар, апп-ын дүрэм', 'Session length, limits, rules for apps'),
  },
  {
    id: 'assistant',
    icon: 'chat',
    title: say('AI туслах', 'AI assistant'),
    text: say('Ямар загвар ажиллаж, ямар мэдээлэл авах', 'Which model answers and what it may see'),
  },
  { id: 'running', icon: 'gauge', title: say('Ажиллагаа', 'Running'), text: say('Сайтыг нээх, хаах, засварын горим', 'Opening, closing, maintenance') },
  { id: 'watching', icon: 'bell', title: say('Хяналт', 'Monitoring'), text: say('Хэмжүүр, дохионы системийн хаяг', 'Where metrics and alerts are') },
  { id: 'other', icon: 'sliders', title: say('Бусад', 'Other'), text: say('Бусад тохиргоо', 'Everything else') },
];

type SettingWords = { group: GroupId; title: Said; text: Said; options?: Record<string, Said> };
const button = (name: string): Pick<SettingWords, 'group' | 'title' | 'text'> => ({
  group: 'signin',
  title: say(`${name}-ээр нэвтрэх`, `Sign in with ${name}`),
  text: say('Эхлээд «Түлхүүрүүд» хэсэгт түлхүүрийг нь оруулна.', 'Needs its keys first, under Keys.'),
});

export const settingWords: Record<string, SettingWords> = {
  'brand.name': {
    group: 'look',
    title: say('Платформын нэр', 'Platform name'),
    text: say('Нэвтрэх үед хүнд харагдах нэр.', 'The name people see when they sign in.'),
  },
  'brand.samples': {
    group: 'look',
    title: say('Жишээ чарт', 'Sample charts'),
    text: say('Нүүр хуудсанд бүх төрлийн чартыг жишээ өгөгдлөөр харуулна.', 'The home page shows all kinds of chart with made-up data.'),
  },
  'brand.look': {
    group: 'look',
    title: say('Загвар', 'Design'),
    text: say('Хүн өөртөө өөрийг сонгож болно.', 'People can choose another for themselves.'),
    options: {
      bold: say('Classic', 'Classic'),
      gerege: say('Social', 'Social'),
      crystal: say('Glass', 'Glass'),
      soft: say('Зөөлөн', 'Soft'),
      minimal: say('Цэвэр', 'Minimal'),
      editorial: say('Сонин', 'Editorial'),
      glass: say('Цантсан шил', 'Frosted'),
      'soft-tactile': say('Товгор', 'Tactile'),
      'playful-clay': say('Шавар', 'Clay'),
      neubrutalism: say('Зузаан хүрээ', 'Thick lines'),
      aurora: say('Туяа', 'Aurora'),
      'modern-dark': say('Шөнийн', 'Night'),
    },
  },
  'platform.edge_views': {
    group: 'look',
    title: say('Төхөөрөмжийн харагдац', 'Device views'),
    text: say('Компьютер, утас, киоскийн харагдац сонгох товч гаргана.', 'Shows a button for the desktop, phone and kiosk views.'),
  },
  'platform.access_mode': {
    group: 'signin',
    title: say('Хэн нэвтрэх вэ', 'Who can sign in'),
    text: say('Бүртгэлгүй хүн анх нэвтрэхэд данс үүсэх эсэх.', 'Whether a new person gets an account on their first sign-in.'),
    options: { public: say('Бүх хүн', 'Everyone'), private: say('Зөвхөн бүртгэлтэй хүн', 'Only people already registered') },
  },
  'auth.eid_login': {
    group: 'signin',
    title: say('e-ID-ээр нэвтрэх', 'Sign in with e-ID'),
    text: say('Үндсэн арга. Бусад нь унтарсан бол үргэлж асаалттай.', 'The main way in; always on when the others are off.'),
  },
  'auth.username_login': {
    group: 'signin',
    title: say('Нууц үгээр нэвтрэх', 'Sign in with a password'),
    text: say('Нэвтрэх нэр эсвэл и-мэйл, нууц үгээр.', 'With a user name or e-mail and a password.'),
  },
  'auth.passkey_login': {
    group: 'signin',
    title: say('Passkey-ээр нэвтрэх', 'Sign in with a passkey'),
    text: say('Нууц үгээр нэвтрэх асаалттай үед ажиллана.', 'Works while password sign-in is on.'),
  },
  'auth.google_login': button('Google'),
  'auth.google_allowed_domains': {
    group: 'signin',
    title: say('Google-ийн зөвшөөрсөн домэйн', 'Allowed Google domains'),
    text: say('Таслалаар тусгаарлана, жишээ нь dgov.mn. Хоосон бол шалгахгүй.', 'Separated by commas, such as dgov.mn. Empty means any.'),
  },
  'auth.apple_login': button('Apple'),
  'auth.facebook_login': button('Facebook'),
  'auth.x_login': button('X'),
  'auth.github_login': button('GitHub'),
  'auth.signin_landing': {
    group: 'signin',
    title: say('Нэвтэрсний дараа', 'After signing in'),
    text: say('Аль орчин эхэлж нээгдэх.', 'Which workspace opens first.'),
    options: { home: say('Хувийн орчин', 'Personal'), team: say('Багийн орчин', 'Team') },
  },
  'admin.require_second_factor': {
    group: 'security',
    title: say('Админы нэмэлт баталгаа', 'Second factor for administrators'),
    text: say('«Платформ» таб зөвхөн нууц үгээс илүү баталгаагаар нээгдэнэ.', 'The Platform tab needs more than a password.'),
  },
  'session.idle_timeout': {
    group: 'security',
    title: say('Ашиглаагүй бол гаргах', 'Sign out when idle'),
    text: say('Энэ хугацаанд юу ч хийгээгүй хүнийг гаргана. 0 бол гаргахгүй.', 'After this long without use. 0 means never.'),
  },
  'session.ttl': {
    group: 'security',
    title: say('Нэг нэвтрэлтийн хугацаа', 'Length of a sign-in'),
    text: say('Дараа нь дахин нэвтэрнэ. 1 цагаас 90 хоног.', 'Then people sign in again. From 1 hour to 90 days.'),
  },
  'api.requests_per_minute': {
    group: 'security',
    title: say('Минутын хүсэлтийн хязгаар', 'Requests a minute'),
    text: say('Нэг хүний илгээж болох тоо. 0 бол хязгааргүй.', 'For one person. 0 means no limit.'),
  },
  'oauth.redirect_hosts': {
    group: 'security',
    title: say('Апп буцаж болох домэйн', 'Domains apps return to'),
    text: say('Нэвтрэлтийн дараа апп руу буцах хаягууд, таслалаар.', 'Where apps may return after a sign-in, separated by commas.'),
  },
  'apps.isolation': {
    group: 'security',
    title: say('Аппыг тусгаарлах', 'Isolating apps'),
    text: say('Аппын хамгаалалтын дүрмийг мөрдүүлэх эсэх.', 'Whether the protection rules for apps are enforced.'),
    options: { enforce: say('Мөрдүүлэх', 'Enforce'), warn: say('Зөвхөн анхааруулах', 'Only warn') },
  },
  'signing.personal_named_signer': {
    group: 'security',
    title: say('Өөр хүний дугаараар гарын үсэг хүсэх', 'Asking another person to sign'),
    text: say('e-ID холбоогүй хүн регистрийн дугаар бичиж хүсэлт явуулж болох эсэх.', 'Whether a person without e-ID may name a signer by national ID.'),
  },
  'ai.provider': {
    group: 'assistant',
    title: say('AI үйлчилгээ', 'AI provider'),
    text: say('Түлхүүр нь «Түлхүүрүүд» хэсэгт орсон байна.', 'Its key has to be set under Keys.'),
    options: {
      gemini: say('Gemini', 'Gemini'),
      openai: say('OpenAI', 'OpenAI'),
      anthropic: say('Claude', 'Claude'),
      deepseek: say('DeepSeek', 'DeepSeek'),
      qwen: say('Qwen', 'Qwen'),
    },
  },
  'ai.model': {
    group: 'assistant',
    title: say('Загвар', 'Model'),
    text: say('Хоосон бол үйлчилгээний анхдагч загвар.', 'Empty means the provider’s default.'),
  },
  'ai.models': {
    group: 'assistant',
    title: say('Сонгож болох нэмэлт загвар', 'More models to choose'),
    text: say('Чат дээр сонгогдоно, таслалаар.', 'Offered in a chat, separated by commas.'),
  },
  'ai.data_policy': {
    group: 'assistant',
    title: say('AI-д очих мэдээлэл', 'What the AI receives'),
    text: say('Платформын мэдээллээс юу гадагш гарах.', 'What leaves the platform.'),
    options: {
      off: say('Юу ч биш (AI унтарна)', 'Nothing (AI is off)'),
      blind: say('Зөвхөн асуулт, хувийн мэдээлэлгүй', 'Only questions, without personal data'),
      public: say('Асуулт ба нийтийн мэдээлэл', 'Questions and public knowledge'),
      local: say('Бүгд, зөвхөн өөрийн серверт', 'Everything, to our own server only'),
    },
  },
  'ai.tts_model': { group: 'assistant', title: say('Дуу хоолойн загвар', 'Voice model'), text: say('Уншиж өгөхөд ашиглана.', 'Used to read answers aloud.') },
  'ai.assistant_registration': {
    group: 'assistant',
    title: say('Гадны AI туслах холбогдох', 'Outside AI assistants'),
    text: say('Claude, ChatGPT, Gemini энд холбогдож болох эсэх.', 'Whether Claude, ChatGPT or Gemini may connect here.'),
  },
  'platform.launched': {
    group: 'running',
    title: say('Сайт нээлттэй', 'The site is open'),
    text: say('Хаавал хэн ч нэвтэрч чадахгүй.', 'When closed, nobody can sign in.'),
  },
  'platform.maintenance': {
    group: 'running',
    title: say('Засварын горим', 'Maintenance'),
    text: say('Хүмүүс зөвхөн харна, өөрчилж чадахгүй.', 'People can look but not change anything.'),
  },
  'platform.maintenance_message': {
    group: 'running',
    title: say('Засварын мэдэгдэл', 'Maintenance message'),
    text: say('Засварын үед хүмүүст харагдана.', 'Shown to people during maintenance.'),
  },
  'catalog.sync_interval': {
    group: 'running',
    title: say('Аппын жагсаалт шинэчлэх', 'Refreshing the app list'),
    text: say('Хэдэн хугацаа тутам.', 'How often.'),
  },
  'observability.prometheus_url': {
    group: 'watching',
    title: say('Хэмжүүр (Prometheus)', 'Metrics (Prometheus)'),
    text: say('Хэмжүүр уншдаг хаяг.', 'Where metrics are read.'),
  },
  'observability.alertmanager_url': {
    group: 'watching',
    title: say('Дохио (Alertmanager)', 'Alerts (Alertmanager)'),
    text: say('Идэвхтэй дохио уншдаг хаяг.', 'Where active alerts are read.'),
  },
  'observability.grafana_url': {
    group: 'watching',
    title: say('Самбар (Grafana)', 'Dashboards (Grafana)'),
    text: say('Хяналтын самбарын холбоос.', 'The link to the dashboards.'),
  },
};

/** Provider is one service the platform holds keys of, and what each key is called there. */
export type Provider = {
  id: string;
  icon: IconName;
  title: Said;
  text: Said;
  fields: Record<string, string>;
  docs?: string;
  /** The page of this platform the service has to be told it returns to. */
  back?: string;
};

const google = 'https://console.cloud.google.com/apis/credentials';
const answers = say('AI туслахын хариулт.', 'The assistant’s answers.');
const signin = (name: string) => say(`${name}-ээр нэвтрэх товч.`, `The button to sign in with ${name}.`);

export const providers: Provider[] = [
  {
    id: 'google-connectors',
    icon: 'plug',
    title: say('Google холболтууд', 'Google connections'),
    text: say('Хүн Drive, Meet, Gmail, Docs, Sheets-ээ холбоход.', 'For people to connect Drive, Meet, Gmail, Docs and Sheets.'),
    fields: { 'google.oauth_client_id': 'Client ID', 'google.oauth_client_secret': 'Client secret' },
    docs: google,
    back: '/connectors/callback',
  },
  {
    id: 'eid',
    icon: 'shield',
    title: say('e-ID Mongolia', 'e-ID Mongolia'),
    text: say('e-ID-ээр нэвтрэх, гарын үсэг зурах.', 'Signing in and signing with e-ID.'),
    fields: { 'eid.rp_uuid': 'RP UUID', 'eid.rp_secret': 'RP secret' },
    docs: 'https://developer.eidmongolia.mn/dev',
  },
  {
    id: 'gemini',
    icon: 'chat',
    title: say('Gemini', 'Gemini'),
    text: say('AI туслах, дуу хоолой, орчуулга.', 'The assistant, voice and translation.'),
    fields: { 'ai.gemini_api_key': 'API key' },
    docs: 'https://aistudio.google.com/apikey',
  },
  {
    id: 'anthropic',
    icon: 'chat',
    title: say('Claude', 'Claude'),
    text: answers,
    fields: { 'ai.anthropic_api_key': 'API key' },
    docs: 'https://console.anthropic.com/settings/keys',
  },
  {
    id: 'openai',
    icon: 'chat',
    title: say('OpenAI', 'OpenAI'),
    text: answers,
    fields: { 'ai.openai_api_key': 'API key' },
    docs: 'https://platform.openai.com/api-keys',
  },
  {
    id: 'deepseek',
    icon: 'chat',
    title: say('DeepSeek', 'DeepSeek'),
    text: answers,
    fields: { 'ai.deepseek_api_key': 'API key' },
    docs: 'https://platform.deepseek.com/api_keys',
  },
  {
    id: 'qwen',
    icon: 'chat',
    title: say('Qwen', 'Qwen'),
    text: answers,
    fields: { 'ai.qwen_api_key': 'API key' },
    docs: 'https://bailian.console.alibabacloud.com/?apiKey=1',
  },
  {
    id: 'google-login',
    icon: 'key',
    title: say('Google нэвтрэлт', 'Google sign-in'),
    text: signin('Google'),
    fields: { 'auth.google_client_id': 'Client ID', 'auth.google_client_secret': 'Client secret' },
    docs: google,
    back: '/api/v1/auth/google/callback',
  },
  {
    id: 'apple',
    icon: 'key',
    title: say('Apple нэвтрэлт', 'Apple sign-in'),
    text: signin('Apple'),
    fields: {
      'auth.apple_client_id': 'Services ID',
      'auth.apple_team_id': 'Team ID',
      'auth.apple_key_id': 'Key ID',
      'auth.apple_private_key': 'Private key (.p8)',
    },
    docs: 'https://developer.apple.com/account/resources/identifiers/list/serviceId',
  },
  {
    id: 'facebook',
    icon: 'key',
    title: say('Facebook нэвтрэлт', 'Facebook sign-in'),
    text: signin('Facebook'),
    fields: { 'auth.facebook_client_id': 'App ID', 'auth.facebook_client_secret': 'App secret' },
    docs: 'https://developers.facebook.com/apps',
  },
  {
    id: 'x',
    icon: 'key',
    title: say('X нэвтрэлт', 'X sign-in'),
    text: signin('X'),
    fields: { 'auth.x_client_id': 'Client ID', 'auth.x_client_secret': 'Client secret' },
    docs: 'https://developer.x.com/en/portal/dashboard',
  },
  {
    id: 'github',
    icon: 'key',
    title: say('GitHub нэвтрэлт', 'GitHub sign-in'),
    text: signin('GitHub'),
    fields: { 'auth.github_client_id': 'Client ID', 'auth.github_client_secret': 'Client secret' },
    docs: 'https://github.com/settings/developers',
  },
  {
    id: 'develop-github',
    icon: 'code',
    title: say('Хөгжүүлэлтийн GitHub', 'GitHub for development'),
    text: say(
      'ChatGPT-ээс өгсөн даалгаврын кодыг бичих fine-grained token. Зөвхөн хөгжүүлэх repo-уудыг сонгож, Contents, Pull requests-ийг Read and write, Actions-ыг Read болгоно.',
      'The fine-grained token that writes the code of tasks given from ChatGPT. Choose only the repositories to develop; Contents and Pull requests read and write, Actions read.',
    ),
    fields: { 'develop.github_token': 'Token' },
    docs: 'https://github.com/settings/personal-access-tokens/new',
  },
  {
    id: 'develop-telegram',
    icon: 'send',
    title: say('Даалгаврын явц Telegram-д', 'Task progress in Telegram'),
    text: say(
      'Даалгаврын алхам бүрийг нэг чатад мэдээлнэ. @BotFather-ээр bot үүсгэж, чатдаа нэмээд, чатынхаа дугаарыг оруулна.',
      'Tells one chat of every step of a task. Make a bot with @BotFather, add it to the chat, and enter the chat’s id.',
    ),
    fields: { 'develop.telegram_token': 'Bot token', 'develop.telegram_chat': 'Chat ID' },
    docs: 'https://core.telegram.org/bots/features#botfather',
  },
  {
    id: 'gerege',
    icon: 'bell',
    title: say('Мэдэгдэл илгээх', 'Sending messages'),
    text: say('И-мэйл, SMS, байгууллагын лавлагаа (Gerege API).', 'E-mail, SMS and organisation look-ups (Gerege API).'),
    fields: { 'gerege.api_key': 'API key', 'gerege.email_sender_id': 'Sender ID' },
  },
  {
    id: 'email',
    icon: 'note',
    title: say('И-мэйл баталгаажуулах', 'E-mail verification'),
    text: say('Урилга, нууц үг сэргээх захидал.', 'Invitations and password recovery.'),
    fields: { 'email.verify_api_key': 'API key' },
  },
];
