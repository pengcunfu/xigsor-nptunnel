"""
远程FRP管理面板

管理远程Linux服务器上的FRP服务
"""

from PySide6.QtWidgets import (QWidget, QVBoxLayout, QHBoxLayout, QGridLayout,
                             QLabel, QLineEdit, QPushButton, QCheckBox,
                             QGroupBox, QTextEdit, QMessageBox, QSpinBox,
                             QProgressBar, QFileDialog)
from PySide6.QtCore import Qt, QThread, Signal
from PySide6.QtGui import QFont
from pathlib import Path


class RemoteFrpPanel(QWidget):
    """远程FRP管理面板"""

    # 信号
    log_signal = Signal(str, str)

    def __init__(self, config_manager, ssh_manager, parent=None):
        super().__init__(parent)
        self.config_manager = config_manager
        self.ssh_manager = ssh_manager

        # 加载管理器
        self._init_managers()

        # UI布局
        self.init_ui()

        # 加载配置
        self.load_config()

    def _init_managers(self):
        """初始化管理器"""
        try:
            from resource_manager import FrpResourceManager
            from frp_deployment import FrpDeploymentManager
            from frp_service_manager import FrpServiceManager

            self.resource_mgr = FrpResourceManager()
            self.deployment_mgr = FrpDeploymentManager(self.resource_mgr)
            self.service_mgr = FrpServiceManager()

        except Exception as e:
            self.log_signal.emit(f"初始化管理器失败: {str(e)}", "error")

    def init_ui(self):
        """初始化UI"""
        layout = QVBoxLayout(self)

        # SSH连接配置
        ssh_group = self._create_ssh_group()
        layout.addWidget(ssh_group)

        # FRP部署配置
        deploy_group = self._create_deploy_group()
        layout.addWidget(deploy_group)

        # 服务管理
        service_group = self._create_service_group()
        layout.addWidget(service_group)

        # 进度条
        self.progress_bar = QProgressBar()
        self.progress_bar.setVisible(False)
        layout.addWidget(self.progress_bar)

        layout.addStretch()

    def _create_ssh_group(self) -> QGroupBox:
        """创建SSH连接组"""
        group = QGroupBox("SSH连接配置")
        layout = QGridLayout(group)

        # 主机地址
        layout.addWidget(QLabel("主机地址:"), 0, 0)
        self.host_edit = QLineEdit()
        self.host_edit.setPlaceholderText("192.168.1.100")
        layout.addWidget(self.host_edit, 0, 1)

        # 端口
        layout.addWidget(QLabel("端口:"), 1, 0)
        self.port_edit = QSpinBox()
        self.port_edit.setRange(1, 65535)
        self.port_edit.setValue(22)
        layout.addWidget(self.port_edit, 1, 1)

        # 用户名
        layout.addWidget(QLabel("用户名:"), 2, 0)
        self.username_edit = QLineEdit()
        self.username_edit.setPlaceholderText("root")
        layout.addWidget(self.username_edit, 2, 1)

        # 密码
        layout.addWidget(QLabel("密码:"), 3, 0)
        self.password_edit = QLineEdit()
        self.password_edit.setEchoMode(QLineEdit.Password)
        layout.addWidget(self.password_edit, 3, 1)

        # SSH密钥选项
        self.use_key_checkbox = QCheckBox("使用SSH密钥")
        layout.addWidget(self.use_key_checkbox, 4, 0, 1, 2)

        # 密钥文件路径
        self.key_path_edit = QLineEdit()
        self.key_path_edit.setPlaceholderText("私钥文件路径")
        self.key_path_edit.setEnabled(False)
        layout.addWidget(self.key_path_edit, 5, 0)

        self.browse_key_btn = QPushButton("浏览")
        self.browse_key_btn.setEnabled(False)
        self.browse_key_btn.clicked.connect(self.browse_ssh_key)
        layout.addWidget(self.browse_key_btn, 5, 1)

        # 测试连接按钮
        self.test_ssh_btn = QPushButton("测试SSH连接")
        self.test_ssh_btn.clicked.connect(self.test_ssh_connection)
        layout.addWidget(self.test_ssh_btn, 6, 0, 1, 2)

        # 连接信号
        self.use_key_checkbox.stateChanged.connect(self.on_use_key_changed)

        return group

    def _create_deploy_group(self) -> QGroupBox:
        """创建部署配置组"""
        group = QGroupBox("FRP部署")
        layout = QGridLayout(group)

        # 安装路径
        layout.addWidget(QLabel("安装路径:"), 0, 0)
        self.install_path_edit = QLineEdit("/opt/frp")
        layout.addWidget(self.install_path_edit, 0, 1)

        # 平台信息
        layout.addWidget(QLabel("目标平台:"), 1, 0)
        platform_layout = QHBoxLayout()

        self.platform_combo = QLineEdit("linux")
        self.platform_combo.setReadOnly(True)
        platform_layout.addWidget(self.platform_combo)

        self.arch_combo = QLineEdit("amd64")
        self.arch_combo.setReadOnly(True)
        platform_layout.addWidget(self.arch_combo)

        layout.addLayout(platform_layout, 1, 1)

        # 部署状态
        layout.addWidget(QLabel("部署状态:"), 2, 0)
        self.deploy_status_label = QLabel("未部署")
        layout.addWidget(self.deploy_status_label, 2, 1)

        # 操作按钮
        button_layout = QHBoxLayout()

        self.deploy_btn = QPushButton("部署FRP到服务器")
        self.deploy_btn.clicked.connect(self.deploy_frp)
        button_layout.addWidget(self.deploy_btn)

        self.check_status_btn = QPushButton("检查状态")
        self.check_status_btn.clicked.connect(self.check_frp_status)
        button_layout.addWidget(self.check_status_btn)

        self.uninstall_btn = QPushButton("卸载FRP")
        self.uninstall_btn.clicked.connect(self.uninstall_frp)
        button_layout.addWidget(self.uninstall_btn)

        layout.addLayout(button_layout, 3, 0, 1, 2)

        return group

    def _create_service_group(self) -> QGroupBox:
        """创建服务管理组"""
        group = QGroupBox("服务管理")
        layout = QVBoxLayout(group)

        # 服务端服务
        server_layout = QHBoxLayout()
        server_layout.addWidget(QLabel("FRPS (服务端):"))

        self.start_frps_btn = QPushButton("启动")
        self.start_frps_btn.clicked.connect(lambda: self.control_service("server", "start"))
        server_layout.addWidget(self.start_frps_btn)

        self.stop_frps_btn = QPushButton("停止")
        self.stop_frps_btn.clicked.connect(lambda: self.control_service("server", "stop"))
        server_layout.addWidget(self.stop_frps_btn)

        self.restart_frps_btn = QPushButton("重启")
        self.restart_frps_btn.clicked.connect(lambda: self.control_service("server", "restart"))
        server_layout.addWidget(self.restart_frps_btn)

        layout.addLayout(server_layout)

        # 客户端服务
        client_layout = QHBoxLayout()
        client_layout.addWidget(QLabel("FRPC (客户端):"))

        self.start_frpc_btn = QPushButton("启动")
        self.start_frpc_btn.clicked.connect(lambda: self.control_service("client", "start"))
        client_layout.addWidget(self.start_frpc_btn)

        self.stop_frpc_btn = QPushButton("停止")
        self.stop_frpc_btn.clicked.connect(lambda: self.control_service("client", "stop"))
        client_layout.addWidget(self.stop_frpc_btn)

        self.restart_frpc_btn = QPushButton("重启")
        self.restart_frpc_btn.clicked.connect(lambda: self.control_service("client", "restart"))
        client_layout.addWidget(self.restart_frpc_btn)

        layout.addLayout(client_layout)

        return group

    def on_use_key_changed(self, state):
        """SSH密钥选项变化"""
        use_key = (state == Qt.Checked)
        self.password_edit.setEnabled(not use_key)
        self.key_path_edit.setEnabled(use_key)
        self.browse_key_btn.setEnabled(use_key)

    def browse_ssh_key(self):
        """浏览SSH密钥文件"""
        file_path, _ = QFileDialog.getOpenFileName(
            self, "选择SSH私钥文件", "", "私钥文件 (*.pem *.key);;所有文件 (*)"
        )
        if file_path:
            self.key_path_edit.setText(file_path)

    def test_ssh_connection(self):
        """测试SSH连接"""
        self.log_signal.emit("开始测试SSH连接...", "info")

        host = self.host_edit.text()
        port = self.port_edit.value()
        username = self.username_edit.text()
        password = self.password_edit.text()

        if not all([host, username]):
            QMessageBox.warning(self, "错误", "请填写完整的连接信息")
            return

        try:
            if self.use_key_checkbox.isChecked():
                key_path = self.key_path_edit.text()
                if not key_path:
                    QMessageBox.warning(self, "错误", "请指定SSH密钥文件路径")
                    return
                result = self.ssh_manager.test_connection_with_key(host, port, username, key_path)
            else:
                if not password:
                    QMessageBox.warning(self, "错误", "请输入密码")
                    return
                result = self.ssh_manager.test_connection_with_password(host, port, username, password)

            if result:
                self.log_signal.emit("SSH连接测试成功!", "success")
                QMessageBox.information(self, "成功", "SSH连接测试成功!")
            else:
                self.log_signal.emit("SSH连接测试失败!", "error")
                QMessageBox.warning(self, "失败", "SSH连接测试失败!")

        except Exception as e:
            self.log_signal.emit(f"SSH连接测试出错: {str(e)}", "error")
            QMessageBox.critical(self, "错误", f"SSH连接测试出错: {str(e)}")

    def deploy_frp(self):
        """部署FRP到服务器"""
        reply = QMessageBox.question(
            self, "确认部署",
            "确定要将FRP部署到服务器吗？\n这将上传FRP文件并配置systemd服务。",
            QMessageBox.Yes | QMessageBox.No
        )

        if reply != QMessageBox.Yes:
            return

        ssh_config = self._get_ssh_config()
        if not ssh_config:
            QMessageBox.warning(self, "警告", "请填写完整的SSH配置")
            return

        # 创建部署线程
        self.deploy_thread = DeployThread(
            self.deployment_mgr,
            self.ssh_manager,
            ssh_config,
            self.install_path_edit.text()
        )
        self.deploy_thread.log_signal.connect(self.log_signal.emit)
        self.deploy_thread.finished_signal.connect(self.on_deploy_finished)
        self.deploy_thread.start()

        self.progress_bar.setVisible(True)
        self.progress_bar.setRange(0, 0)  # 无限进度条

    def check_frp_status(self):
        """检查FRP状态"""
        ssh_config = self._get_ssh_config()
        if not ssh_config:
            QMessageBox.warning(self, "警告", "请填写完整的SSH配置")
            return

        try:
            status = self.deployment_mgr.check_remote_frp_status(
                self.ssh_manager,
                ssh_config,
                self.install_path_edit.text()
            )

            if status.get('error'):
                self.log_signal.emit(f"检查状态失败: {status['error']}", "error")
                return

            # 显示状态
            if status['installed']:
                info = f"已安装 (版本: {status['version']})\n"
                info += f"FRPS: {'运行中' if status['frps_running'] else '已停止'}"
                if status['frps_enabled']:
                    info += " (开机自启)"
                info += f"\nFRPC: {'运行中' if status['frpc_running'] else '已停止'}"
                if status['frpc_enabled']:
                    info += " (开机自启)"

                self.deploy_status_label.setText(info)
                self.log_signal.emit("FRP状态检查完成", "success")
            else:
                self.deploy_status_label.setText("未安装")
                self.log_signal.emit("服务器未安装FRP", "warning")

        except Exception as e:
            self.log_signal.emit(f"检查状态失败: {str(e)}", "error")

    def uninstall_frp(self):
        """卸载FRP"""
        reply = QMessageBox.question(
            self, "确认卸载",
            "确定要从服务器卸载FRP吗？\n这将停止服务并删除所有FRP文件。",
            QMessageBox.Yes | QMessageBox.No
        )

        if reply != QMessageBox.Yes:
            return

        ssh_config = self._get_ssh_config()
        if not ssh_config:
            QMessageBox.warning(self, "警告", "请填写完整的SSH配置")
            return

        success, message = self.deployment_mgr.uninstall_remote_frp(
            self.ssh_manager,
            ssh_config,
            self.install_path_edit.text(),
            lambda msg: self.log_signal.emit(msg, "info")
        )

        if success:
            self.log_signal.emit(message, "success")
            QMessageBox.information(self, "成功", message)
            self.deploy_status_label.setText("未安装")
        else:
            self.log_signal.emit(message, "error")
            QMessageBox.warning(self, "失败", message)

    def control_service(self, service_type: str, action: str):
        """控制服务（启动/停止/重启）"""
        ssh_config = self._get_ssh_config()
        if not ssh_config:
            QMessageBox.warning(self, "警告", "请填写完整的SSH配置")
            return

        try:
            if action == "start":
                success = self.service_mgr.start_service(
                    host=ssh_config["host"],
                    port=ssh_config["port"],
                    username=ssh_config["username"],
                    password=ssh_config.get("password") if not ssh_config.get("use_key") else None,
                    key_path=ssh_config.get("key_path") if ssh_config.get("use_key") else None,
                    service_type=service_type,
                    install_path=self.install_path_edit.text(),
                    progress_callback=lambda msg: self.log_signal.emit(msg, "info")
                )
            elif action == "stop":
                success = self.service_mgr.stop_service(
                    host=ssh_config["host"],
                    port=ssh_config["port"],
                    username=ssh_config["username"],
                    password=ssh_config.get("password") if not ssh_config.get("use_key") else None,
                    key_path=ssh_config.get("key_path") if ssh_config.get("use_key") else None,
                    service_type=service_type,
                    install_path=self.install_path_edit.text(),
                    progress_callback=lambda msg: self.log_signal.emit(msg, "info")
                )
            elif action == "restart":
                success = self.service_mgr.restart_service(
                    host=ssh_config["host"],
                    port=ssh_config["port"],
                    username=ssh_config["username"],
                    password=ssh_config.get("password") if not ssh_config.get("use_key") else None,
                    key_path=ssh_config.get("key_path") if ssh_config.get("use_key") else None,
                    service_type=service_type,
                    install_path=self.install_path_edit.text(),
                    progress_callback=lambda msg: self.log_signal.emit(msg, "info")
                )

            if success:
                self.log_signal.emit(f"{service_type.upper()} {action}成功", "success")
            else:
                self.log_signal.emit(f"{service_type.upper()} {action}失败", "error")

        except Exception as e:
            self.log_signal.emit(f"控制服务失败: {str(e)}", "error")

    def on_deploy_finished(self, success: bool):
        """部署完成回调"""
        self.progress_bar.setVisible(False)
        if success:
            QMessageBox.information(self, "完成", "FRP部署完成!")
            self.check_frp_status()
        else:
            QMessageBox.warning(self, "失败", "FRP部署失败，请查看日志了解详情")

    def _get_ssh_config(self) -> dict:
        """获取SSH配置"""
        host = self.host_edit.text()
        port = self.port_edit.value()
        username = self.username_edit.text()
        password = self.password_edit.text()

        if not all([host, username]):
            return None

        return {
            "host": host,
            "port": port,
            "username": username,
            "password": password,
            "use_key": self.use_key_checkbox.isChecked(),
            "key_path": self.key_path_edit.text()
        }

    def load_config(self):
        """加载配置"""
        # 从config_manager加载SSH配置
        ssh_config = self.config_manager.get_ssh_config()

        self.host_edit.setText(ssh_config.get("host", ""))
        self.port_edit.setValue(ssh_config.get("port", 22))
        self.username_edit.setText(ssh_config.get("username", ""))
        self.password_edit.setText(ssh_config.get("password", ""))
        self.use_key_checkbox.setChecked(ssh_config.get("use_key", False))
        self.key_path_edit.setText(ssh_config.get("key_path", ""))

        # 从config_manager加载FRP配置
        frp_config = self.config_manager.get_frp_config()
        self.install_path_edit.setText(frp_config.get("install_path", "/opt/frp"))


class DeployThread(QThread):
    """部署线程"""
    log_signal = Signal(str, str)
    finished_signal = Signal(bool)

    def __init__(self, deployment_mgr, ssh_manager, ssh_config, install_path):
        super().__init__()
        self.deployment_mgr = deployment_mgr
        self.ssh_manager = ssh_manager
        self.ssh_config = ssh_config
        self.install_path = install_path

    def run(self):
        try:
            success, message = self.deployment_mgr.deploy_to_remote_server(
                self.ssh_manager,
                self.ssh_config,
                platform='linux',
                arch='amd64',
                install_path=self.install_path,
                progress_callback=lambda msg: self.log_signal.emit(msg, "info")
            )

            if success:
                self.log_signal.emit(message, "success")
            else:
                self.log_signal.emit(message, "error")

            self.finished_signal.emit(success)

        except Exception as e:
            self.log_signal.emit(f"部署异常: {str(e)}", "error")
            self.finished_signal.emit(False)
