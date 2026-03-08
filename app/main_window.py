"""
主窗口 - 重构版本

集成本地FRP管理和远程FRP管理功能
"""

import sys
import os
from PySide6.QtWidgets import (QApplication, QMainWindow, QWidget, QVBoxLayout,
                             QHBoxLayout, QGridLayout, QLabel, QLineEdit,
                             QPushButton, QTextEdit, QTabWidget, QGroupBox,
                             QSpinBox, QComboBox, QCheckBox, QProgressBar,
                             QFileDialog, QMessageBox, QFrame, QDialog,
                             QDialogButtonBox, QFormLayout, QMenuBar, QMenu,
                             QSplitter)
from PySide6.QtCore import Qt, QThread, Signal, QTimer
from PySide6.QtGui import QFont, QIcon, QPixmap, QAction

from ssh_manager import SSHManager
from frp_service_manager import FrpServiceManager
from config_manager import ConfigManager
from tunnel_config_dialog import TunnelConfigDialog

# 导入新的UI面板
try:
    from ui.local_frp_panel import LocalFrpPanel
    from ui.remote_frp_panel import RemoteFrpPanel
except ImportError:
    # 如果在app目录外运行
    sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
    from ui.local_frp_panel import LocalFrpPanel
    from ui.remote_frp_panel import RemoteFrpPanel


class MainWindow(QMainWindow):
    """主窗口"""

    def __init__(self):
        super().__init__()
        self.ssh_manager = SSHManager()
        self.service_manager = FrpServiceManager()
        self.config_manager = ConfigManager()

        self.init_ui()
        self.create_menu_bar()
        self.load_config()
        self.setup_connections()

    def setup_connections(self):
        """设置信号连接"""
        # SSH连接信号
        self.use_key_checkbox.stateChanged.connect(self.on_use_key_changed)

        # 预设配置信号
        self.preset_ssh_checkbox.stateChanged.connect(self.on_preset_changed)
        self.preset_web_checkbox.stateChanged.connect(self.on_preset_changed)
        self.preset_rdp_checkbox.stateChanged.connect(self.on_preset_changed)

        # 连接本地FRP面板的日志信号
        if hasattr(self.local_frp_panel, 'log_signal'):
            self.local_frp_panel.log_signal.connect(self.log_message)

        # 连接远程FRP面板的日志信号
        if hasattr(self.remote_frp_panel, 'log_signal'):
            self.remote_frp_panel.log_signal.connect(self.log_message)

    def init_ui(self):
        """初始化UI"""
        self.setWindowTitle("内网穿透工具 (基于FRP) v2.0")
        self.setGeometry(100, 100, 1200, 800)

        # 创建中央窗口
        central_widget = QWidget()
        self.setCentralWidget(central_widget)

        # 创建主布局（使用Splitter分割）
        main_splitter = QSplitter(Qt.Horizontal)

        # 左侧：配置面板（标签页）
        config_tab_widget = QTabWidget()

        # FRP配置标签页
        frp_tab = self.create_frp_tab()
        config_tab_widget.addTab(frp_tab, "FRP配置")

        # 穿透配置标签页
        tunnel_tab = self.create_tunnel_tab()
        config_tab_widget.addTab(tunnel_tab, "穿透配置")

        # 本地FRP管理标签页（新增）
        self.local_frp_panel = LocalFrpPanel()
        config_tab_widget.addTab(self.local_frp_panel, "本地FRP")

        # 远程FRP管理标签页（新增）
        self.remote_frp_panel = RemoteFrpPanel(self.config_manager, self.ssh_manager)
        config_tab_widget.addTab(self.remote_frp_panel, "远程FRP")

        main_splitter.addWidget(config_tab_widget)

        # 右侧：日志面板
        log_panel = self.create_log_panel()
        main_splitter.addWidget(log_panel)

        # 设置分割器比例
        main_splitter.setStretchFactor(0, 2)
        main_splitter.setStretchFactor(1, 1)

        # 设置中央布局
        main_layout = QHBoxLayout(central_widget)
        main_layout.addWidget(main_splitter)

    def create_frp_tab(self):
        """创建FRP配置标签页"""
        tab = QWidget()
        layout = QGridLayout(tab)

        # SSH服务器配置（用于远程部署）
        ssh_group = QGroupBox("SSH服务器配置（远程部署用）")
        ssh_layout = QGridLayout(ssh_group)

        ssh_layout.addWidget(QLabel("主机地址:"), 0, 0)
        self.host_edit = QLineEdit()
        self.host_edit.setPlaceholderText("192.168.1.100")
        ssh_layout.addWidget(self.host_edit, 0, 1)

        ssh_layout.addWidget(QLabel("端口:"), 0, 2)
        self.port_edit = QSpinBox()
        self.port_edit.setRange(1, 65535)
        self.port_edit.setValue(22)
        self.port_edit.setMaximumWidth(80)
        ssh_layout.addWidget(self.port_edit, 0, 3)

        ssh_layout.addWidget(QLabel("用户名:"), 1, 0)
        self.username_edit = QLineEdit()
        self.username_edit.setPlaceholderText("root")
        ssh_layout.addWidget(self.username_edit, 1, 1)

        ssh_layout.addWidget(QLabel("密码:"), 1, 2)
        self.password_edit = QLineEdit()
        self.password_edit.setEchoMode(QLineEdit.Password)
        ssh_layout.addWidget(self.password_edit, 1, 3)

        # SSH密钥选项
        self.use_key_checkbox = QCheckBox("使用SSH密钥")
        ssh_layout.addWidget(self.use_key_checkbox, 2, 0, 1, 2)

        self.key_path_edit = QLineEdit()
        self.key_path_edit.setPlaceholderText("私钥文件路径")
        self.key_path_edit.setEnabled(False)
        ssh_layout.addWidget(self.key_path_edit, 2, 2, 1, 2)

        self.browse_key_btn = QPushButton("浏览...")
        self.browse_key_btn.setEnabled(False)
        self.browse_key_btn.clicked.connect(self.browse_ssh_key)
        ssh_layout.addWidget(self.browse_key_btn, 2, 4)

        layout.addWidget(ssh_group, 0, 0)

        # FRP安装路径配置
        path_group = QGroupBox("FRP安装路径配置")
        path_layout = QGridLayout(path_group)

        path_layout.addWidget(QLabel("安装路径:"), 0, 0)
        self.install_path_edit = QLineEdit("/opt/frp")
        path_layout.addWidget(self.install_path_edit, 0, 1)

        layout.addWidget(path_group, 1, 0)

        # 服务端配置
        server_group = QGroupBox("服务端配置")
        server_layout = QGridLayout(server_group)

        server_layout.addWidget(QLabel("绑定端口:"), 0, 0)
        self.server_port_edit = QSpinBox()
        self.server_port_edit.setRange(1, 65535)
        self.server_port_edit.setValue(7000)
        server_layout.addWidget(self.server_port_edit, 0, 1)

        server_layout.addWidget(QLabel("仪表板端口:"), 1, 0)
        self.dashboard_port_edit = QSpinBox()
        self.dashboard_port_edit.setRange(1, 65535)
        self.dashboard_port_edit.setValue(7500)
        server_layout.addWidget(self.dashboard_port_edit, 1, 1)

        server_layout.addWidget(QLabel("仪表板用户:"), 2, 0)
        self.dashboard_user_edit = QLineEdit("admin")
        server_layout.addWidget(self.dashboard_user_edit, 2, 1)

        server_layout.addWidget(QLabel("仪表板密码:"), 3, 0)
        self.dashboard_pass_edit = QLineEdit()
        self.dashboard_pass_edit.setEchoMode(QLineEdit.Password)
        server_layout.addWidget(self.dashboard_pass_edit, 3, 1)

        self.enable_dashboard_checkbox = QCheckBox("启用仪表板")
        self.enable_dashboard_checkbox.setChecked(True)
        server_layout.addWidget(self.enable_dashboard_checkbox, 4, 0, 1, 2)

        layout.addWidget(server_group, 2, 0)

        return tab

    def create_tunnel_tab(self):
        """创建穿透配置标签页"""
        tab = QWidget()
        layout = QVBoxLayout(tab)

        # 穿透规则列表
        self.tunnel_list = QTextEdit()
        self.tunnel_list.setMaximumHeight(200)
        self.tunnel_list.setPlaceholderText("穿透规则将在这里显示...")
        layout.addWidget(QLabel("穿透规则列表:"))
        layout.addWidget(self.tunnel_list)

        # 添加穿透规则按钮
        add_tunnel_layout = QHBoxLayout()
        self.add_tunnel_btn = QPushButton("添加穿透规则")
        self.add_tunnel_btn.clicked.connect(self.add_tunnel_rule)
        self.edit_tunnel_btn = QPushButton("编辑规则")
        self.edit_tunnel_btn.clicked.connect(self.edit_tunnel_rule)
        self.remove_tunnel_btn = QPushButton("删除规则")
        self.remove_tunnel_btn.clicked.connect(self.remove_tunnel_rule)
        add_tunnel_layout.addWidget(self.add_tunnel_btn)
        add_tunnel_layout.addWidget(self.edit_tunnel_btn)
        add_tunnel_layout.addWidget(self.remove_tunnel_btn)
        layout.addLayout(add_tunnel_layout)

        # 预设配置
        preset_group = QGroupBox("预设配置")
        preset_layout = QGridLayout(preset_group)

        self.preset_ssh_checkbox = QCheckBox("SSH端口转发 (本地22 -> 远程2222)")
        self.preset_web_checkbox = QCheckBox("Web服务转发 (本地80 -> 远端8080)")
        self.preset_rdp_checkbox = QCheckBox("RDP远程桌面 (本地3389 -> 远程33389)")

        preset_layout.addWidget(self.preset_ssh_checkbox, 0, 0)
        preset_layout.addWidget(self.preset_web_checkbox, 1, 0)
        preset_layout.addWidget(self.preset_rdp_checkbox, 2, 0)

        layout.addWidget(preset_group)

        # 操作按钮
        button_layout = QHBoxLayout()
        self.config_btn = QPushButton("生成配置")
        self.config_btn.clicked.connect(self.generate_config)
        button_layout.addWidget(self.config_btn)
        button_layout.addStretch()
        layout.addLayout(button_layout)

        return tab

    def create_log_panel(self):
        """创建日志面板"""
        panel = QWidget()
        layout = QVBoxLayout(panel)

        layout.addWidget(QLabel("操作日志:"))

        # 日志文本框
        self.log_text = QTextEdit()
        self.log_text.setReadOnly(True)
        self.log_text.setFont(QFont("Consolas", 9))
        layout.addWidget(self.log_text)

        # 日志控制按钮
        log_control_layout = QHBoxLayout()

        self.clear_log_btn = QPushButton("清空日志")
        self.clear_log_btn.clicked.connect(self.clear_log)
        log_control_layout.addWidget(self.clear_log_btn)

        self.save_log_btn = QPushButton("保存日志")
        self.save_log_btn.clicked.connect(self.save_log)
        log_control_layout.addWidget(self.save_log_btn)

        log_control_layout.addStretch()

        layout.addLayout(log_control_layout)

        return panel

    def on_use_key_changed(self, state):
        """处理SSH密钥选项变化"""
        use_key = (state == Qt.Checked)
        self.password_edit.setEnabled(not use_key)
        self.key_path_edit.setEnabled(use_key)
        self.browse_key_btn.setEnabled(use_key)

    def on_preset_changed(self):
        """处理预设配置变化"""
        self.update_tunnel_list_display()

    def load_config(self):
        """加载配置到界面"""
        # 加载SSH配置
        ssh_config = self.config_manager.get_ssh_config()
        self.host_edit.setText(ssh_config.get("host", ""))
        self.port_edit.setValue(ssh_config.get("port", 22))
        self.username_edit.setText(ssh_config.get("username", ""))
        self.password_edit.setText(ssh_config.get("password", ""))
        self.use_key_checkbox.setChecked(ssh_config.get("use_key", False))
        self.key_path_edit.setText(ssh_config.get("key_path", ""))

        # 加载FRP配置
        frp_config = self.config_manager.get_frp_config()
        self.install_path_edit.setText(frp_config.get("install_path", "/opt/frp"))
        self.server_port_edit.setValue(frp_config.get("server_port", 7000))
        self.dashboard_port_edit.setValue(frp_config.get("dashboard_port", 7500))
        self.dashboard_user_edit.setText(frp_config.get("dashboard_user", "admin"))
        self.dashboard_pass_edit.setText(frp_config.get("dashboard_password", ""))
        self.enable_dashboard_checkbox.setChecked(frp_config.get("enable_dashboard", True))

        # 更新穿透配置显示
        self.update_tunnel_list_display()

    def save_config(self):
        """保存界面配置"""
        # 保存SSH配置
        ssh_config = {
            "host": self.host_edit.text(),
            "port": self.port_edit.value(),
            "username": self.username_edit.text(),
            "password": self.password_edit.text(),
            "use_key": self.use_key_checkbox.isChecked(),
            "key_path": self.key_path_edit.text()
        }
        self.config_manager.set_ssh_config(ssh_config)

        # 保存FRP配置
        frp_config = {
            "install_path": self.install_path_edit.text(),
            "server_port": self.server_port_edit.value(),
            "dashboard_port": self.dashboard_port_edit.value(),
            "dashboard_user": self.dashboard_user_edit.text(),
            "dashboard_password": self.dashboard_pass_edit.text(),
            "enable_dashboard": self.enable_dashboard_checkbox.isChecked()
        }
        self.config_manager.set_frp_config(frp_config)

        # 添加到最近服务器列表
        if ssh_config.get("host"):
            from datetime import datetime
            ssh_config["last_used"] = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
            self.config_manager.add_recent_server(ssh_config)

    def update_tunnel_list_display(self):
        """更新穿透规则列表显示"""
        tunnels = self.config_manager.get_tunnel_configs()
        preset_tunnels = self.get_preset_tunnels()
        all_tunnels = tunnels + preset_tunnels

        display_text = ""
        for i, tunnel in enumerate(all_tunnels):
            display_text += f"{i+1}. {tunnel['name']}\n"
            display_text += f"   类型: {tunnel['type']}, "
            display_text += f"本地: {tunnel['local_ip']}:{tunnel['local_port']}"

            if tunnel['type'] in ['tcp', 'udp']:
                display_text += f", 远程端口: {tunnel['remote_port']}"
            elif tunnel['type'] in ['http', 'https']:
                if tunnel.get('custom_domains'):
                    display_text += f", 域名: {','.join(tunnel['custom_domains'])}"

            display_text += "\n\n"

        self.tunnel_list.setText(display_text.strip())

    def get_preset_tunnels(self):
        """获取预设的穿透配置"""
        preset_tunnels = []

        if self.preset_ssh_checkbox.isChecked():
            preset_tunnels.append({
                "name": "preset_ssh",
                "type": "tcp",
                "local_ip": "127.0.0.1",
                "local_port": 22,
                "remote_port": 2222,
                "custom_domains": []
            })

        if self.preset_web_checkbox.isChecked():
            preset_tunnels.append({
                "name": "preset_web",
                "type": "http",
                "local_ip": "127.0.0.1",
                "local_port": 80,
                "remote_port": 8080,
                "custom_domains": ["yourdomain.com"]
            })

        if self.preset_rdp_checkbox.isChecked():
            preset_tunnels.append({
                "name": "preset_rdp",
                "type": "tcp",
                "local_ip": "127.0.0.1",
                "local_port": 3389,
                "remote_port": 33389,
                "custom_domains": []
            })

        return preset_tunnels

    def browse_ssh_key(self):
        """浏览SSH私钥文件"""
        file_path, _ = QFileDialog.getOpenFileName(
            self, "选择SSH私钥文件", "", "私钥文件 (*.pem *.key);;所有文件 (*)"
        )
        if file_path:
            self.key_path_edit.setText(file_path)

    def test_ssh_connection(self):
        """测试SSH连接"""
        self.log_message("开始测试SSH连接...")

        host = self.host_edit.text()
        port = self.port_edit.value()
        username = self.username_edit.text()
        password = self.password_edit.text()

        if not all([host, username]):
            self.log_message("错误: 请填写完整的连接信息", "error")
            return

        try:
            if self.use_key_checkbox.isChecked():
                key_path = self.key_path_edit.text()
                if not key_path:
                    self.log_message("错误: 使用SSH密钥时请指定密钥文件路径", "error")
                    return
                result = self.ssh_manager.test_connection_with_key(host, port, username, key_path)
            else:
                if not password:
                    self.log_message("错误: 请输入密码", "error")
                    return
                result = self.ssh_manager.test_connection_with_password(host, port, username, password)

            if result:
                self.log_message("SSH连接测试成功!", "success")
            else:
                self.log_message("SSH连接测试失败!", "error")

        except Exception as e:
            self.log_message(f"SSH连接测试出错: {str(e)}", "error")

    def generate_config(self):
        """生成配置文件"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        try:
            # 生成服务端配置
            server_config = "[common]\n"
            server_config += f"bind_port = {frp_config.get('server_port', 7000)}\n"

            if frp_config.get("enable_dashboard", True):
                server_config += "\n"
                server_config += "[dashboard]\n"
                server_config += "dashboard_addr = 0.0.0.0\n"
                server_config += f"dashboard_port = {frp_config.get('dashboard_port', 7500)}\n"
                server_config += f"dashboard_user = {frp_config.get('dashboard_user', 'admin')}\n"
                server_config += f"dashboard_pwd = {frp_config.get('dashboard_password', '')}\n"

            # 生成客户端配置
            client_config = "[common]\n"
            client_config += f"server_addr = {ssh_config.get('host', '')}\n"
            client_config += f"server_port = {frp_config.get('server_port', 7000)}\n\n"

            tunnels = self.config_manager.get_tunnel_configs() + self.get_preset_tunnels()
            for i, tunnel in enumerate(tunnels):
                tunnel_type = tunnel.get('type', 'tcp')
                local_ip = tunnel.get('local_ip', '127.0.0.1')
                local_port = tunnel.get('local_port', 22)
                remote_port = tunnel.get('remote_port', 2222 + i)
                custom_domains = tunnel.get('custom_domains', [])

                client_config += f"[{tunnel.get('name', f'tunnel_{i}')}]\n"
                client_config += f"type = {tunnel_type}\n"
                client_config += f"local_ip = {local_ip}\n"
                client_config += f"local_port = {local_port}\n"

                if tunnel_type in ['tcp', 'udp']:
                    client_config += f"remote_port = {remote_port}\n"
                elif tunnel_type in ['http', 'https']:
                    if custom_domains:
                        client_config += f"custom_domains = {','.join(custom_domains)}\n"

                client_config += "\n"

            # 保存配置到本地文件
            with open("frps.ini", "w", encoding="utf-8") as f:
                f.write(server_config)

            with open("frpc.ini", "w", encoding="utf-8") as f:
                f.write(client_config)

            self.log_message("配置文件已生成: frps.ini, frpc.ini", "success")

            # 显示配置内容
            self.log_message("\n=== 服务端配置 ===")
            self.log_message(server_config)
            self.log_message("\n=== 客户端配置 ===")
            self.log_message(client_config)

            # 询问是否上传到服务器
            reply = QMessageBox.question(
                self, "上传配置", "是否将配置文件上传到服务器?",
                QMessageBox.Yes | QMessageBox.No
            )

            if reply == QMessageBox.Yes:
                self.upload_config_to_server(server_config, "server")
                self.upload_config_to_server(client_config, "client")

        except Exception as e:
            self.log_message(f"生成配置失败: {str(e)}", "error")

    def upload_config_to_server(self, config_content: str, config_type: str):
        """上传配置到服务器"""
        import tempfile
        import os

        try:
            ssh_config = self.config_manager.get_ssh_config()
            frp_config = self.config_manager.get_frp_config()

            # 连接到服务器
            if ssh_config.get("use_key"):
                if not self.ssh_manager.connect_with_key(
                    ssh_config.get("host"),
                    ssh_config.get("port", 22),
                    ssh_config.get("username"),
                    ssh_config.get("key_path"),
                    ssh_config.get("password")
                ):
                    raise Exception("SSH密钥连接失败")
            else:
                if not self.ssh_manager.connect_with_password(
                    ssh_config.get("host"),
                    ssh_config.get("port", 22),
                    ssh_config.get("username"),
                    ssh_config.get("password")
                ):
                    raise Exception("SSH密码连接失败")

            # 确定配置文件名和路径
            config_filename = f"frp{'s' if config_type == 'server' else 'c'}.ini"
            install_path = frp_config.get("install_path", "/opt/frp")
            remote_config_path = os.path.join(install_path, config_filename)

            # 创建临时文件
            with tempfile.NamedTemporaryFile(mode='w', delete=False, suffix='.ini') as f:
                f.write(config_content)
                temp_file = f.name

            # 上传配置文件
            self.ssh_manager.upload_file(temp_file, remote_config_path)

            # 设置权限
            self.ssh_manager.execute_command(f"chmod 644 {remote_config_path}")

            # 删除临时文件
            os.unlink(temp_file)

            self.log_message(f"{config_type}配置上传成功", "success")

        except Exception as e:
            self.log_message(f"上传配置失败: {str(e)}", "error")
        finally:
            self.ssh_manager.disconnect()

    def add_tunnel_rule(self):
        """添加穿透规则"""
        dialog = TunnelConfigDialog(self)
        if dialog.exec() == QDialog.Accepted:
            tunnel_config = dialog.get_tunnel_config()

            # 验证配置
            errors = self.config_manager.validate_tunnel_config(tunnel_config)
            if errors:
                QMessageBox.warning(self, "配置错误", "\n".join(errors))
                return

            # 添加配置
            if self.config_manager.add_tunnel_config(tunnel_config):
                self.log_message(f"穿透规则 '{tunnel_config['name']}' 添加成功", "success")
                self.update_tunnel_list_display()
            else:
                self.log_message("添加穿透规则失败", "error")

    def edit_tunnel_rule(self):
        """编辑穿透规则"""
        self.log_message("编辑功能暂未实现")

    def remove_tunnel_rule(self):
        """删除穿透规则"""
        self.log_message("删除功能暂未实现")

    def clear_log(self):
        """清空日志"""
        self.log_text.clear()

    def save_log(self):
        """保存日志"""
        file_path, _ = QFileDialog.getSaveFileName(
            self, "保存日志", "frp_log.txt", "文本文件 (*.txt);;所有文件 (*)"
        )
        if file_path:
            try:
                with open(file_path, 'w', encoding='utf-8') as f:
                    f.write(self.log_text.toPlainText())
                self.log_message(f"日志已保存到: {file_path}")
            except Exception as e:
                self.log_message(f"保存日志失败: {str(e)}", "error")

    def log_message(self, message, level="info"):
        """添加日志消息"""
        from datetime import datetime

        timestamp = datetime.now().strftime("%Y-%m-%d %H:%M:%S")

        if level == "error":
            formatted_message = f'<span style="color: red;">[{timestamp}] ERROR: {message}</span>'
        elif level == "success":
            formatted_message = f'<span style="color: green;">[{timestamp}] SUCCESS: {message}</span>'
        elif level == "warning":
            formatted_message = f'<span style="color: orange;">[{timestamp}] WARNING: {message}</span>'
        else:
            formatted_message = f'[{timestamp}] {message}'

        self.log_text.append(formatted_message)

    def create_menu_bar(self):
        """创建菜单栏"""
        menubar = self.menuBar()

        # 文件菜单
        file_menu = menubar.addMenu('文件(&F)')

        # 导入配置
        import_config_action = QAction('导入配置(&I)', self)
        import_config_action.setShortcut('Ctrl+I')
        import_config_action.triggered.connect(self.import_config)
        file_menu.addAction(import_config_action)

        # 导出配置
        export_config_action = QAction('导出配置(&E)', self)
        export_config_action.setShortcut('Ctrl+E')
        export_config_action.triggered.connect(self.export_config)
        file_menu.addAction(export_config_action)

        file_menu.addSeparator()

        # 退出
        exit_action = QAction('退出(&X)', self)
        exit_action.setShortcut('Ctrl+Q')
        exit_action.triggered.connect(self.close)
        file_menu.addAction(exit_action)

        # 帮助菜单
        help_menu = menubar.addMenu('帮助(&H)')

        # 关于
        about_action = QAction('关于(&A)', self)
        about_action.triggered.connect(self.show_about)
        help_menu.addAction(about_action)

    def import_config(self):
        """导入配置"""
        file_path, _ = QFileDialog.getOpenFileName(
            self, "导入配置文件", "", "JSON文件 (*.json);;所有文件 (*)"
        )
        if file_path:
            try:
                if self.config_manager.import_config(file_path):
                    self.load_config()
                    self.log_message("配置导入成功", "success")
                    QMessageBox.information(self, "成功", "配置导入成功！")
                else:
                    self.log_message("配置导入失败", "error")
                    QMessageBox.warning(self, "失败", "配置导入失败！")
            except Exception as e:
                self.log_message(f"导入配置出错: {str(e)}", "error")
                QMessageBox.critical(self, "错误", f"导入配置出错: {str(e)}")

    def export_config(self):
        """导出配置"""
        file_path, _ = QFileDialog.getSaveFileName(
            self, "导出配置文件", "frp_config_export.json", "JSON文件 (*.json);;所有文件 (*)"
        )
        if file_path:
            try:
                if self.config_manager.export_config(file_path, False):
                    self.log_message(f"配置已导出到: {file_path}", "success")
                    QMessageBox.information(self, "成功", f"配置已导出到: {file_path}")
                else:
                    self.log_message("配置导出失败", "error")
                    QMessageBox.warning(self, "失败", "配置导出失败！")
            except Exception as e:
                self.log_message(f"导出配置出错: {str(e)}", "error")
                QMessageBox.critical(self, "错误", f"导出配置出错: {str(e)}")

    def show_about(self):
        """显示关于对话框"""
        about_text = """
<h2>内网穿透工具 v2.0</h2>
<p><b>基于:</b> FRP (Fast Reverse Proxy)</p>

<h3>新功能特性:</h3>
<ul>
<li>🖥️ 本地FRP管理（支持双模式运行）</li>
<li>🌐 远程FRP部署和管理</li>
<li>⚙️ 8种常用穿透模板</li>
<li>🚀 Windows服务注册和管理</li>
<li>💨 临时进程模式</li>
</ul>

<h3>开发者:</h3>
<p><b>作者:</b> pengcunfu</p>

<h3>开源协议:</h3>
<p>本工具仅供学习和合法用途使用。</p>
        """

        QMessageBox.about(self, "关于", about_text)

    def closeEvent(self, event):
        """窗口关闭事件"""
        # 停止所有临时进程
        if hasattr(self.local_frp_panel, 'process_mgr'):
            self.local_frp_panel.process_mgr.stop_all_processes()

        # 保存配置
        self.save_config()
        event.accept()


if __name__ == "__main__":
    app = QApplication(sys.argv)
    window = MainWindow()
    window.show()
    sys.exit(app.exec())
