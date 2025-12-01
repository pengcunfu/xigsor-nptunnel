import sys
import os
from PySide6.QtWidgets import (QApplication, QMainWindow, QWidget, QVBoxLayout,
                             QHBoxLayout, QGridLayout, QLabel, QLineEdit,
                             QPushButton, QTextEdit, QTabWidget, QGroupBox,
                             QSpinBox, QComboBox, QCheckBox, QProgressBar,
                             QFileDialog, QMessageBox, QFrame, QDialog,
                             QDialogButtonBox, QFormLayout, QMenuBar, QMenu)
from PySide6.QtCore import Qt, QThread, Signal, QTimer
from PySide6.QtGui import QIntValidator
from PySide6.QtGui import QFont, QIcon, QPixmap, QAction

from ssh_manager import SSHManager
from frp_installer import FrpInstaller
from frp_service_manager import FrpServiceManager
from config_manager import ConfigManager
from tunnel_config_dialog import TunnelConfigDialog

class MainWindow(QMainWindow):
    def __init__(self):
        super().__init__()
        self.ssh_manager = SSHManager()
        self.frp_installer = FrpInstaller()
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
        index = self.frp_version_combo.findText(frp_config.get("version", "v0.52.3"))
        if index >= 0:
            self.frp_version_combo.setCurrentIndex(index)
        self.install_path_edit.setText(frp_config.get("install_path", "/opt/frp"))

        os_index = self.os_combo.findText(frp_config.get("os_type", "linux"))
        if os_index >= 0:
            self.os_combo.setCurrentIndex(os_index)

        arch_index = self.arch_combo.findText(frp_config.get("arch", "amd64"))
        if arch_index >= 0:
            self.arch_combo.setCurrentIndex(arch_index)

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
            "version": self.frp_version_combo.currentText(),
            "install_path": self.install_path_edit.text(),
            "os_type": self.os_combo.currentText(),
            "arch": self.arch_combo.currentText(),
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

    def init_ui(self):
        self.setWindowTitle("内网穿透工具 (基于FRP)")
        self.setGeometry(100, 100, 1000, 700)

        # 创建中央窗口
        central_widget = QWidget()
        self.setCentralWidget(central_widget)

        # 创建主布局
        main_layout = QHBoxLayout(central_widget)

        # 创建左侧配置面板
        config_panel = self.create_config_panel()

        # 创建右侧日志面板
        log_panel = self.create_log_panel()

        # 添加到主布局
        main_layout.addWidget(config_panel, 1)
        main_layout.addWidget(log_panel, 1)

    def create_config_panel(self):
        """创建配置面板"""
        panel = QWidget()
        layout = QVBoxLayout(panel)

        # 创建标签页
        tab_widget = QTabWidget()

        # SSH连接配置标签页
        ssh_tab = self.create_ssh_tab()
        tab_widget.addTab(ssh_tab, "SSH连接")

        # FRP配置标签页
        frp_tab = self.create_frp_tab()
        tab_widget.addTab(frp_tab, "FRP配置")

        # 穿透配置标签页
        tunnel_tab = self.create_tunnel_tab()
        tab_widget.addTab(tunnel_tab, "穿透配置")

        layout.addWidget(tab_widget)

        # 添加操作按钮
        button_layout = self.create_operation_buttons()
        layout.addLayout(button_layout)

        return panel

    def create_ssh_tab(self):
        """创建SSH连接配置标签页"""
        tab = QWidget()
        layout = QGridLayout(tab)

        # 服务器信息组
        server_group = QGroupBox("服务器信息")
        server_layout = QGridLayout(server_group)

        server_layout.addWidget(QLabel("主机地址:"), 0, 0)
        self.host_edit = QLineEdit()
        self.host_edit.setPlaceholderText("192.168.1.100")
        server_layout.addWidget(self.host_edit, 0, 1)

        server_layout.addWidget(QLabel("端口:"), 1, 0)
        self.port_edit = QSpinBox()
        self.port_edit.setRange(1, 65535)
        self.port_edit.setValue(22)
        server_layout.addWidget(self.port_edit, 1, 1)

        server_layout.addWidget(QLabel("用户名:"), 2, 0)
        self.username_edit = QLineEdit()
        self.username_edit.setPlaceholderText("root")
        server_layout.addWidget(self.username_edit, 2, 1)

        server_layout.addWidget(QLabel("密码:"), 3, 0)
        self.password_edit = QLineEdit()
        self.password_edit.setEchoMode(QLineEdit.Password)
        server_layout.addWidget(self.password_edit, 3, 1)

        # SSH密钥选项
        self.use_key_checkbox = QCheckBox("使用SSH密钥")
        server_layout.addWidget(self.use_key_checkbox, 4, 0, 1, 2)

        self.key_path_edit = QLineEdit()
        self.key_path_edit.setPlaceholderText("私钥文件路径")
        self.key_path_edit.setEnabled(False)
        server_layout.addWidget(self.key_path_edit, 5, 0)

        self.browse_key_btn = QPushButton("浏览")
        self.browse_key_btn.setEnabled(False)
        self.browse_key_btn.clicked.connect(self.browse_ssh_key)
        server_layout.addWidget(self.browse_key_btn, 5, 1)

        layout.addWidget(server_group, 0, 0)

        # 连接测试按钮
        self.test_ssh_btn = QPushButton("测试SSH连接")
        self.test_ssh_btn.clicked.connect(self.test_ssh_connection)
        layout.addWidget(self.test_ssh_btn, 1, 0)

        return tab

    def create_frp_tab(self):
        """创建FRP配置标签页"""
        tab = QWidget()
        layout = QGridLayout(tab)

        # FRP版本配置
        version_group = QGroupBox("FRP版本配置")
        version_layout = QGridLayout(version_group)

        version_layout.addWidget(QLabel("FRP版本:"), 0, 0)
        self.frp_version_combo = QComboBox()
        self.frp_version_combo.addItems(["v0.52.3", "v0.51.3", "v0.50.0", "v0.49.0"])
        version_layout.addWidget(self.frp_version_combo, 0, 1)

        version_layout.addWidget(QLabel("安装路径:"), 1, 0)
        self.install_path_edit = QLineEdit("/opt/frp")
        version_layout.addWidget(self.install_path_edit, 1, 1)

        version_layout.addWidget(QLabel("操作系统:"), 2, 0)
        self.os_combo = QComboBox()
        self.os_combo.addItems(["linux", "windows", "darwin"])
        version_layout.addWidget(self.os_combo, 2, 1)

        version_layout.addWidget(QLabel("架构:"), 3, 0)
        self.arch_combo = QComboBox()
        self.arch_combo.addItems(["amd64", "arm64", "386", "arm"])
        version_layout.addWidget(self.arch_combo, 3, 1)

        layout.addWidget(version_group, 0, 0)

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

        layout.addWidget(server_group, 1, 0)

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
        self.remove_tunnel_btn = QPushButton("删除规则")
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

        return tab

    def create_operation_buttons(self):
        """创建操作按钮"""
        layout = QVBoxLayout()

        # 进度条
        self.progress_bar = QProgressBar()
        self.progress_bar.setVisible(False)
        layout.addWidget(self.progress_bar)

        # 主要操作按钮
        button_layout = QGridLayout()

        self.install_btn = QPushButton("安装FRP")
        self.install_btn.clicked.connect(self.install_frp)
        button_layout.addWidget(self.install_btn, 0, 0)

        self.config_btn = QPushButton("生成配置")
        self.config_btn.clicked.connect(self.generate_config)
        button_layout.addWidget(self.config_btn, 0, 1)

        self.start_btn = QPushButton("启动服务")
        self.start_btn.clicked.connect(self.start_frp)
        button_layout.addWidget(self.start_btn, 1, 0)

        self.stop_btn = QPushButton("停止服务")
        self.stop_btn.clicked.connect(self.stop_frp)
        button_layout.addWidget(self.stop_btn, 1, 1)

        self.restart_btn = QPushButton("重启服务")
        self.restart_btn.clicked.connect(self.restart_frp)
        button_layout.addWidget(self.restart_btn, 2, 0)

        self.status_btn = QPushButton("查看状态")
        self.status_btn.clicked.connect(self.check_status)
        button_layout.addWidget(self.status_btn, 2, 1)

        layout.addLayout(button_layout)

        return layout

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

    def install_frp(self):
        """安装FRP"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        if not all([ssh_config.get("host"), ssh_config.get("username")]):
            QMessageBox.warning(self, "错误", "请填写完整的SSH连接信息")
            return

        if not ssh_config.get("password") and not ssh_config.get("use_key"):
            QMessageBox.warning(self, "错误", "请提供密码或SSH密钥")
            return

        self.progress_bar.setVisible(True)
        self.progress_bar.setRange(0, 0)  # 无限进度条

        # 创建安装线程
        self.install_thread = InstallThread(
            self.frp_installer, ssh_config, frp_config, self.get_preset_tunnels()
        )
        self.install_thread.progress_signal.connect(self.log_message)
        self.install_thread.finished_signal.connect(self.on_install_finished)
        self.install_thread.start()

    def generate_config(self):
        """生成配置文件"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        try:
            # 生成服务端配置
            server_config = self.frp_installer.generate_server_config(
                bind_port=frp_config.get("server_port", 7000),
                dashboard_port=frp_config.get("dashboard_port", 7500),
                dashboard_user=frp_config.get("dashboard_user", "admin"),
                dashboard_password=frp_config.get("dashboard_password", ""),
                enable_dashboard=frp_config.get("enable_dashboard", True)
            )

            # 生成客户端配置
            tunnels = self.config_manager.get_tunnel_configs() + self.get_preset_tunnels()
            client_config = self.frp_installer.generate_client_config(
                server_addr=ssh_config.get("host", ""),
                server_port=frp_config.get("server_port", 7000),
                tunnels=tunnels
            )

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
        try:
            ssh_config = self.config_manager.get_ssh_config()
            frp_config = self.config_manager.get_frp_config()

            success = self.frp_installer.install_config_on_server(
                host=ssh_config.get("host"),
                port=ssh_config.get("port", 22),
                username=ssh_config.get("username"),
                password=ssh_config.get("password") if not ssh_config.get("use_key") else None,
                key_path=ssh_config.get("key_path") if ssh_config.get("use_key") else None,
                config_content=config_content,
                config_type=config_type,
                install_path=frp_config.get("install_path", "/opt/frp")
            )

            if success:
                self.log_message(f"{config_type}配置上传成功", "success")
            else:
                self.log_message(f"{config_type}配置上传失败", "error")

        except Exception as e:
            self.log_message(f"上传配置失败: {str(e)}", "error")

    def start_frp(self):
        """启动FRP服务"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        # 询问启动哪个服务
        reply = QMessageBox.question(
            self, "选择服务", "请选择要启动的服务:",
            QMessageBox.Save,  # Save = 服务端, No = 客户端, Cancel = 取消
        )

        service_type = None
        if reply == QMessageBox.Save:
            service_type = "server"
        elif reply == QMessageBox.No:
            service_type = "client"
        else:
            return

        self.progress_bar.setVisible(True)
        self.progress_bar.setRange(0, 0)

        # 创建服务控制线程
        self.service_thread = ServiceThread(
            self.service_manager, ssh_config, frp_config, service_type, "start"
        )
        self.service_thread.progress_signal.connect(self.log_message)
        self.service_thread.finished_signal.connect(self.on_service_finished)
        self.service_thread.start()

    def stop_frp(self):
        """停止FRP服务"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        # 询问停止哪个服务
        reply = QMessageBox.question(
            self, "选择服务", "请选择要停止的服务:",
            QMessageBox.Save,  # Save = 服务端, No = 客户端
        )

        service_type = "server" if reply == QMessageBox.Save else "client"

        self.progress_bar.setVisible(True)
        self.progress_bar.setRange(0, 0)

        # 创建服务控制线程
        self.service_thread = ServiceThread(
            self.service_manager, ssh_config, frp_config, service_type, "stop"
        )
        self.service_thread.progress_signal.connect(self.log_message)
        self.service_thread.finished_signal.connect(self.on_service_finished)
        self.service_thread.start()

    def restart_frp(self):
        """重启FRP服务"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        # 询问重启哪个服务
        reply = QMessageBox.question(
            self, "选择服务", "请选择要重启的服务:",
            QMessageBox.Save,  # Save = 服务端, No = 客户端
        )

        service_type = "server" if reply == QMessageBox.Save else "client"

        self.progress_bar.setVisible(True)
        self.progress_bar.setRange(0, 0)

        # 创建服务控制线程
        self.service_thread = ServiceThread(
            self.service_manager, ssh_config, frp_config, service_type, "restart"
        )
        self.service_thread.progress_signal.connect(self.log_message)
        self.service_thread.finished_signal.connect(self.on_service_finished)
        self.service_thread.start()

    def check_status(self):
        """检查服务状态"""
        self.save_config()

        ssh_config = self.config_manager.get_ssh_config()
        frp_config = self.config_manager.get_frp_config()

        try:
            # 检查服务端状态
            server_status = self.service_manager.get_service_status(
                host=ssh_config.get("host"),
                port=ssh_config.get("port", 22),
                username=ssh_config.get("username"),
                password=ssh_config.get("password") if not ssh_config.get("use_key") else None,
                key_path=ssh_config.get("key_path") if ssh_config.get("use_key") else None,
                service_type="server",
                install_path=frp_config.get("install_path", "/opt/frp")
            )

            self.log_message("=== 服务端状态 ===")
            self.log_message(f"服务名: {server_status['service_name']}")
            self.log_message(f"systemd服务状态: {'运行中' if server_status['service_active'] else '未运行'}")
            self.log_message(f"进程状态: {'运行中' if server_status['process_running'] else '未运行'}")
            self.log_message(f"进程数量: {server_status['process_count']}")
            self.log_message(f"开机自启: {'已启用' if server_status['service_enabled'] else '未启用'}")

            # 检查客户端状态
            client_status = self.service_manager.get_service_status(
                host=ssh_config.get("host"),
                port=ssh_config.get("port", 22),
                username=ssh_config.get("username"),
                password=ssh_config.get("password") if not ssh_config.get("use_key") else None,
                key_path=ssh_config.get("key_path") if ssh_config.get("use_key") else None,
                service_type="client",
                install_path=frp_config.get("install_path", "/opt/frp")
            )

            self.log_message("\n=== 客户端状态 ===")
            self.log_message(f"服务名: {client_status['service_name']}")
            self.log_message(f"systemd服务状态: {'运行中' if client_status['service_active'] else '未运行'}")
            self.log_message(f"进程状态: {'运行中' if client_status['process_running'] else '未运行'}")
            self.log_message(f"进程数量: {client_status['process_count']}")
            self.log_message(f"开机自启: {'已启用' if client_status['service_enabled'] else '未启用'}")

            if client_status.get("last_error"):
                self.log_message(f"错误: {client_status['last_error']}", "error")

        except Exception as e:
            self.log_message(f"检查状态失败: {str(e)}", "error")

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
        # 这里可以实现编辑功能，暂时简化处理
        self.log_message("编辑功能暂未实现")

    def remove_tunnel_rule(self):
        """删除穿透规则"""
        # 这里可以实现删除功能，暂时简化处理
        self.log_message("删除功能暂未实现")

    def on_install_finished(self, success: bool):
        """安装完成回调"""
        self.progress_bar.setVisible(False)
        if success:
            QMessageBox.information(self, "完成", "FRP安装完成!")
        else:
            QMessageBox.warning(self, "失败", "FRP安装失败，请查看日志了解详情")

    def on_service_finished(self, success: bool):
        """服务操作完成回调"""
        self.progress_bar.setVisible(False)
        if success:
            QMessageBox.information(self, "完成", "服务操作完成!")
        else:
            QMessageBox.warning(self, "失败", "服务操作失败，请查看日志了解详情")

    def closeEvent(self, event):
        """窗口关闭事件"""
        self.save_config()
        event.accept()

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

    def create_menu_bar(self):
        """创建菜单栏"""
        menubar = self.menuBar()

        # 文件菜单
        file_menu = menubar.addMenu('文件(&F)')

        # 导入配置
        import_config_action = QAction('导入配置(&I)', self)
        import_config_action.setShortcut('Ctrl+I')
        import_config_action.setStatusTip('导入配置文件')
        import_config_action.triggered.connect(self.import_config)
        file_menu.addAction(import_config_action)

        # 导出配置
        export_config_action = QAction('导出配置(&E)', self)
        export_config_action.setShortcut('Ctrl+E')
        export_config_action.setStatusTip('导出配置文件')
        export_config_action.triggered.connect(self.export_config)
        file_menu.addAction(export_config_action)

        file_menu.addSeparator()

        # 重置配置
        reset_config_action = QAction('重置配置(&R)', self)
        reset_config_action.setStatusTip('重置为默认配置')
        reset_config_action.triggered.connect(self.reset_config)
        file_menu.addAction(reset_config_action)

        file_menu.addSeparator()

        # 退出
        exit_action = QAction('退出(&X)', self)
        exit_action.setShortcut('Ctrl+Q')
        exit_action.setStatusTip('退出应用程序')
        exit_action.triggered.connect(self.close)
        file_menu.addAction(exit_action)

        # 工具菜单
        tools_menu = menubar.addMenu('工具(&T)')

        # 清理日志
        clear_logs_action = QAction('清理日志(&C)', self)
        clear_logs_action.setStatusTip('清理所有日志文件')
        clear_logs_action.triggered.connect(self.clear_all_logs)
        tools_menu.addAction(clear_logs_action)

        # 网络诊断
        network_diag_action = QAction('网络诊断(&N)', self)
        network_diag_action.setStatusTip('诊断网络连接问题')
        network_diag_action.triggered.connect(self.network_diagnosis)
        tools_menu.addAction(network_diag_action)

        # 帮助菜单
        help_menu = menubar.addMenu('帮助(&H)')

        # 使用手册
        manual_action = QAction('使用手册(&M)', self)
        manual_action.setShortcut('F1')
        manual_action.setStatusTip('打开使用手册')
        manual_action.triggered.connect(self.show_manual)
        help_menu.addAction(manual_action)

        # 在线文档
        online_doc_action = QAction('在线文档(&O)', self)
        online_doc_action.setStatusTip('打开在线文档')
        online_doc_action.triggered.connect(self.open_online_docs)
        help_menu.addAction(online_doc_action)

        help_menu.addSeparator()

        # 检查更新
        check_update_action = QAction('检查更新(&U)', self)
        check_update_action.setStatusTip('检查程序更新')
        check_update_action.triggered.connect(self.check_updates)
        help_menu.addAction(check_update_action)

        help_menu.addSeparator()

        # 关于
        about_action = QAction('关于(&A)', self)
        about_action.setStatusTip('关于本程序')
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
                # 询问是否包含敏感信息
                reply = QMessageBox.question(
                    self, "导出选项", "是否在导出的配置中包含密码等敏感信息？",
                    QMessageBox.Yes | QMessageBox.No
                )
                include_sensitive = (reply == QMessageBox.Yes)

                if self.config_manager.export_config(file_path, include_sensitive):
                    self.log_message(f"配置已导出到: {file_path}", "success")
                    QMessageBox.information(self, "成功", f"配置已导出到: {file_path}")
                else:
                    self.log_message("配置导出失败", "error")
                    QMessageBox.warning(self, "失败", "配置导出失败！")
            except Exception as e:
                self.log_message(f"导出配置出错: {str(e)}", "error")
                QMessageBox.critical(self, "错误", f"导出配置出错: {str(e)}")

    def reset_config(self):
        """重置配置"""
        reply = QMessageBox.question(
            self, "确认重置", "确定要重置所有配置为默认值吗？此操作不可恢复！",
            QMessageBox.Yes | QMessageBox.No
        )
        if reply == QMessageBox.Yes:
            try:
                if self.config_manager.reset_config():
                    self.load_config()
                    self.log_message("配置已重置为默认值", "success")
                    QMessageBox.information(self, "成功", "配置已重置为默认值！")
                else:
                    self.log_message("配置重置失败", "error")
                    QMessageBox.warning(self, "失败", "配置重置失败！")
            except Exception as e:
                self.log_message(f"重置配置出错: {str(e)}", "error")
                QMessageBox.critical(self, "错误", f"重置配置出错: {str(e)}")

    def clear_all_logs(self):
        """清理所有日志"""
        reply = QMessageBox.question(
            self, "确认清理", "确定要清理所有日志吗？",
            QMessageBox.Yes | QMessageBox.No
        )
        if reply == QMessageBox.Yes:
            self.clear_log()
            self.log_message("日志已清理", "success")

    def network_diagnosis(self):
        """网络诊断"""
        try:
            ssh_config = self.config_manager.get_ssh_config()
            host = ssh_config.get("host", "")

            if not host:
                QMessageBox.warning(self, "警告", "请先配置服务器地址！")
                return

            # 创建诊断对话框
            diag_dialog = QDialog(self)
            diag_dialog.setWindowTitle("网络诊断")
            diag_dialog.resize(500, 300)

            layout = QVBoxLayout(diag_dialog)

            result_text = QTextEdit()
            result_text.setReadOnly(True)
            layout.addWidget(QLabel("网络诊断结果:"))
            layout.addWidget(result_text)

            # 执行诊断
            import socket
            import subprocess

            diagnosis = f"正在诊断服务器: {host}\n\n"

            # Ping测试
            try:
                result = subprocess.run(['ping', '-n', '4', host],
                                      capture_output=True, text=True, timeout=10)
                if result.returncode == 0:
                    diagnosis += "✅ Ping测试: 成功\n"
                else:
                    diagnosis += "❌ Ping测试: 失败\n"
            except Exception:
                diagnosis += "❌ Ping测试: 超时或失败\n"

            # 端口测试
            port = ssh_config.get("port", 22)
            try:
                sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                sock.settimeout(5)
                result = sock.connect_ex((host, port))
                sock.close()
                if result == 0:
                    diagnosis += f"✅ 端口 {port} 连通: 成功\n"
                else:
                    diagnosis += f"❌ 端口 {port} 连通: 失败\n"
            except Exception:
                diagnosis += f"❌ 端口 {port} 连通: 失败\n"

            result_text.setText(diagnosis)

            # 关闭按钮
            close_btn = QPushButton("关闭")
            close_btn.clicked.connect(diag_dialog.accept)
            layout.addWidget(close_btn)

            diag_dialog.exec()

        except Exception as e:
            QMessageBox.critical(self, "错误", f"网络诊断出错: {str(e)}")

    def show_manual(self):
        """显示使用手册"""
        try:
            manual_path = os.path.join(os.path.dirname(os.path.dirname(__file__)), 'docs', 'USAGE.md')
            if os.path.exists(manual_path):
                with open(manual_path, 'r', encoding='utf-8') as f:
                    manual_content = f.read()

                # 创建手册对话框
                manual_dialog = QDialog(self)
                manual_dialog.setWindowTitle("使用手册")
                manual_dialog.resize(800, 600)

                layout = QVBoxLayout(manual_dialog)

                manual_text = QTextEdit()
                manual_text.setReadOnly(True)
                manual_text.setPlainText(manual_content)
                manual_text.setFont(QFont("Consolas", 10))
                layout.addWidget(manual_text)

                # 关闭按钮
                close_btn = QPushButton("关闭")
                close_btn.clicked.connect(manual_dialog.accept)
                layout.addWidget(close_btn)

                manual_dialog.exec()
            else:
                QMessageBox.warning(self, "警告", "使用手册文件不存在！")
        except Exception as e:
            QMessageBox.critical(self, "错误", f"打开使用手册出错: {str(e)}")

    def open_online_docs(self):
        """打开在线文档"""
        try:
            import webbrowser
            # 这里可以替换为实际的在线文档URL
            webbrowser.open("https://github.com/fatedier/frp")
            self.log_message("已打开FRP官方文档")
        except Exception as e:
            QMessageBox.critical(self, "错误", f"打开在线文档出错: {str(e)}")

    def check_updates(self):
        """检查更新"""
        QMessageBox.information(self, "检查更新",
                               "当前版本: 1.0.0\n\n暂无可用更新。\n\n"
                               "请关注项目主页获取最新版本信息。")

    def show_about(self):
        """显示关于对话框"""
        about_text = """
<h2>内网穿透工具</h2>
<p><b>版本:</b> 1.0.0</p>
<p><b>基于:</b> FRP (Fast Reverse Proxy)</p>

<h3>功能特性:</h3>
<ul>
<li>🖥️ 现代化图形界面 (PySide6)</li>
<li>🔐 SSH连接管理 (密码/密钥认证)</li>
<li>📦 一键FRP安装配置</li>
<li>🌐 多种穿透类型支持</li>
<li>⚙️ 图形化配置管理</li>
<li>🚀 服务生命周期管理</li>
<li>💾 配置自动保存</li>
<li>📝 详细日志记录</li>
</ul>

<h3>技术栈:</h3>
<ul>
<li><b>前端:</b> PySide6 (Qt6)</li>
<li><b>SSH:</b> Paramiko</li>
<li><b>HTTP:</b> Requests</li>
<li><b>配置:</b> JSON</li>
</ul>

<h3>开源协议:</h3>
<p>本工具仅供学习和合法用途使用。</p>
<p>使用时请遵守相关法律法规。</p>

<p><i>generated with <a href='https://claude.com/claude-code'>Claude Code</a></i></p>
        """

        about_dialog = QDialog(self)
        about_dialog.setWindowTitle("关于")
        about_dialog.resize(500, 600)

        layout = QVBoxLayout(about_dialog)

        about_text_widget = QTextEdit()
        about_text_widget.setReadOnly(True)
        about_text_widget.setHtml(about_text)
        about_text_widget.setFont(QFont("Microsoft YaHei", 9))
        layout.addWidget(about_text_widget)

        # 关闭按钮
        close_btn = QPushButton("确定")
        close_btn.clicked.connect(about_dialog.accept)
        layout.addWidget(close_btn)

        about_dialog.exec()


class InstallThread(QThread):
    """安装线程"""
    progress_signal = Signal(str)
    finished_signal = Signal(bool)

    def __init__(self, installer, ssh_config, frp_config, tunnels):
        super().__init__()
        self.installer = installer
        self.ssh_config = ssh_config
        self.frp_config = frp_config
        self.tunnels = tunnels

    def run(self):
        try:
            success = self.installer.install_frp_on_server(
                host=self.ssh_config.get("host"),
                port=self.ssh_config.get("port", 22),
                username=self.ssh_config.get("username"),
                password=self.ssh_config.get("password") if not self.ssh_config.get("use_key") else None,
                key_path=self.ssh_config.get("key_path") if self.ssh_config.get("use_key") else None,
                version=self.frp_config.get("version", "v0.52.3"),
                install_path=self.frp_config.get("install_path", "/opt/frp"),
                os_type=self.frp_config.get("os_type", "linux"),
                arch=self.frp_config.get("arch", "amd64"),
                progress_callback=self.progress_signal.emit
            )
            self.finished_signal.emit(success)
        except Exception as e:
            self.progress_signal.emit(f"安装异常: {str(e)}")
            self.finished_signal.emit(False)


class ServiceThread(QThread):
    """服务控制线程"""
    progress_signal = Signal(str)
    finished_signal = Signal(bool)

    def __init__(self, manager, ssh_config, frp_config, service_type, action):
        super().__init__()
        self.manager = manager
        self.ssh_config = ssh_config
        self.frp_config = frp_config
        self.service_type = service_type
        self.action = action

    def run(self):
        try:
            success = False

            if self.action == "start":
                success = self.manager.start_service(
                    host=self.ssh_config.get("host"),
                    port=self.ssh_config.get("port", 22),
                    username=self.ssh_config.get("username"),
                    password=self.ssh_config.get("password") if not self.ssh_config.get("use_key") else None,
                    key_path=self.ssh_config.get("key_path") if self.ssh_config.get("use_key") else None,
                    service_type=self.service_type,
                    install_path=self.frp_config.get("install_path", "/opt/frp"),
                    progress_callback=self.progress_signal.emit
                )
            elif self.action == "stop":
                success = self.manager.stop_service(
                    host=self.ssh_config.get("host"),
                    port=self.ssh_config.get("port", 22),
                    username=self.ssh_config.get("username"),
                    password=self.ssh_config.get("password") if not self.ssh_config.get("use_key") else None,
                    key_path=self.ssh_config.get("key_path") if self.ssh_config.get("use_key") else None,
                    service_type=self.service_type,
                    install_path=self.frp_config.get("install_path", "/opt/frp"),
                    progress_callback=self.progress_signal.emit
                )
            elif self.action == "restart":
                success = self.manager.restart_service(
                    host=self.ssh_config.get("host"),
                    port=self.ssh_config.get("port", 22),
                    username=self.ssh_config.get("username"),
                    password=self.ssh_config.get("password") if not self.ssh_config.get("use_key") else None,
                    key_path=self.ssh_config.get("key_path") if self.ssh_config.get("use_key") else None,
                    service_type=self.service_type,
                    install_path=self.frp_config.get("install_path", "/opt/frp"),
                    progress_callback=self.progress_signal.emit
                )

            self.finished_signal.emit(success)
        except Exception as e:
            self.progress_signal.emit(f"服务操作异常: {str(e)}")
            self.finished_signal.emit(False)

if __name__ == "__main__":
    app = QApplication(sys.argv)
    window = MainWindow()
    window.show()
    sys.exit(app.exec())