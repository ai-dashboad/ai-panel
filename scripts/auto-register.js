#!/usr/bin/env node

/**
 * 自动化注册AI服务账号脚本
 * 需要设置环境变量：
 * - GMAIL_EMAIL: 你的Gmail邮箱
 * - GMAIL_PASSWORD: 你的邮箱密码
 */

// 检查环境变量
function checkEnvVariables() {
    const email = process.env.GMAIL_EMAIL;
    const password = process.env.GMAIL_PASSWORD;

    if (!email || !password) {
        console.error('❌ 缺少环境变量！请设置：');
        console.error('export GMAIL_EMAIL="your-email@gmail.com"');
        console.error('export GMAIL_PASSWORD="your-secure-password"');
        process.exit(1);
    }

    console.log('✅ 环境变量检查通过');
    console.log(`📧 Email: ${email}`);

    return { email, password };
}

// DeepSeek注册函数
async function registerDeepSeek(page, email, password) {
    try {
        console.log('🚀 开始注册DeepSeek账号...');

        await page.goto('https://platform.deepseek.com/sign_up');

        // 等待页面加载
        await page.waitForSelector('input[placeholder*="Email"]', { timeout: 10000 });

        // 填写邮箱
        await page.fill('input[placeholder*="Email"]', email);
        console.log('✅ 邮箱已填写');

        // 填写密码
        await page.fill('input[placeholder*="Password"]:not([placeholder*="Confirm"])', password);
        await page.fill('input[placeholder*="Confirm"]', password);
        console.log('✅ 密码已填写');

        // 发送验证码
        await page.click('button:has-text("Send code")');
        console.log('📧 验证码已发送到邮箱');

        // 提示用户手动输入验证码
        console.log('⏰ 请检查邮箱并手动输入验证码完成注册');

        return true;
    } catch (error) {
        console.error('❌ DeepSeek注册失败:', error.message);
        return false;
    }
}

// OpenRouter注册函数
async function registerOpenRouter(page, email, password) {
    try {
        console.log('🚀 开始注册OpenRouter账号...');

        await page.goto('https://openrouter.ai/sign-up');

        // 等待页面加载
        await page.waitForSelector('input[placeholder*="email"]', { timeout: 10000 });

        // 填写邮箱
        await page.fill('input[placeholder*="email"]', email);
        console.log('✅ 邮箱已填写');

        // 填写密码
        await page.fill('input[placeholder*="password"]', password);
        console.log('✅ 密码已填写');

        // 同意条款
        await page.check('input[type="checkbox"]');

        // 点击注册
        await page.click('button:has-text("Continue")');
        console.log('📧 注册请求已提交');

        return true;
    } catch (error) {
        console.error('❌ OpenRouter注册失败:', error.message);
        return false;
    }
}

// 智谱AI注册函数
async function registerZhipuAI(page, email, password) {
    try {
        console.log('🚀 开始注册智谱AI账号...');

        await page.goto('https://open.bigmodel.cn/login');

        // 等待页面加载
        await page.waitForSelector('input[placeholder*="邮箱"]', { timeout: 10000 });

        // 填写邮箱
        await page.fill('input[placeholder*="邮箱"]', email);
        console.log('✅ 邮箱已填写');

        // 点击获取验证码
        await page.click('button:has-text("获取验证码")');
        console.log('📧 验证码已发送到邮箱');

        return true;
    } catch (error) {
        console.error('❌ 智谱AI注册失败:', error.message);
        return false;
    }
}

// 主函数
async function main() {
    const { email, password } = checkEnvVariables();

    console.log('🤖 开始自动化注册AI服务账号...');

    // 这里可以集成Playwright或其他自动化工具
    console.log('📝 账号信息准备就绪：');
    console.log(`📧 Email: ${email}`);
    console.log('🔐 Password: [PROTECTED]');

    console.log('\n🎯 支持的服务：');
    console.log('1. DeepSeek (5M免费tokens/月)');
    console.log('2. OpenRouter (统一API接口)');
    console.log('3. 智谱AI (免费额度)');

    console.log('\n📋 下一步：运行Playwright脚本进行自动化注册');
}

if (require.main === module) {
    main().catch(console.error);
}

module.exports = {
    checkEnvVariables,
    registerDeepSeek,
    registerOpenRouter,
    registerZhipuAI
};